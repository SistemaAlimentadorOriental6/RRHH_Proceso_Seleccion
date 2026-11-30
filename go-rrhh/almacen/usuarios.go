package almacen

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	iteracionesClave    = 600_000 // recomendación de OWASP para PBKDF2-HMAC-SHA256
	maxIntentosFallidos = 5
	bloqueoTrasFallos   = 15 * time.Minute
	// DuracionSesion es lo que dura una sesión abierta antes de pedir la contraseña de nuevo.
	DuracionSesion = 12 * time.Hour
)

// ErrCredenciales cubre tanto "no existe" como "contraseña incorrecta": no se distingue a propósito.
var ErrCredenciales = errors.New("correo o contraseña incorrectos")

// ErrCuentaBloqueada indica demasiados intentos fallidos seguidos.
var ErrCuentaBloqueada = errors.New("cuenta bloqueada temporalmente por intentos fallidos")

// Usuario es quien tiene acceso a la plataforma.
type Usuario struct {
	ID     string `json:"id"`
	Correo string `json:"correo"`
	Nombre string `json:"nombre"`
	Cargo  string `json:"cargo"`
	// Rol es RolRRHH (el equipo) o RolCandidato (cuenta de quien confirmó su asistencia: solo ve la prueba).
	Rol string `json:"rol"`
	// Cedula la trae solo la cuenta de un candidato (va dentro de su correo interno).
	Cedula string `json:"cedula,omitempty"`
}

const (
	RolRRHH      = "rrhh"
	RolCandidato = "candidato"
	// RolPESV es la cuenta del área PESV: solo la prueba técnica de conducción y las pruebas teórica y técnica de validación personal.
	RolPESV = "pesv"
	// RolFisioterapeuta es la cuenta de la fisioterapeuta: solo su evaluación en validación personal.
	RolFisioterapeuta = "fisioterapeuta"
	// RolSIES24 es la cuenta de SIES24: solo el estudio de seguridad en validación personal.
	RolSIES24 = "sies24"
	// RolSST es la cuenta de SST: solo la validación SST en validación personal.
	RolSST = "sst"
)

// HashClave devuelve "pbkdf2-sha256$iteraciones$sal$hash" con una sal aleatoria nueva.
func HashClave(clave string) (string, error) {
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return "", err
	}
	return hashConSal(clave, sal, iteracionesClave)
}

func hashConSal(clave string, sal []byte, iter int) (string, error) {
	h, err := pbkdf2.Key(sha256.New, clave, sal, iter, 32)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iter, b64.EncodeToString(sal), b64.EncodeToString(h)), nil
}

// ClaveCoincide compara en tiempo constante la contraseña con un hash guardado.
func ClaveCoincide(clave, guardado string) bool {
	partes := strings.Split(guardado, "$")
	if len(partes) != 4 || partes[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(partes[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return false
	}
	sal, err := base64.RawStdEncoding.DecodeString(partes[2])
	if err != nil {
		return false
	}
	esperado, err := hashConSal(clave, sal, iter)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(esperado), []byte(guardado)) == 1
}

// hashFicticio se compara cuando el correo no existe, para que responder tarde lo mismo.
var hashFicticio, _ = HashClave("sin-usuario")

func huellaToken(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

// CrearUsuario da de alta al usuario o, si el correo ya existe, actualiza su nombre, cargo y
// rol, cargo y contraseña (y lo reactiva y desbloquea). rol es RolRRHH (si va vacío), RolPESV, RolFisioterapeuta, RolSIES24 o RolSST.
func (a *Almacen) CrearUsuario(ctx context.Context, correo, nombre, cargo, rol, clave string) error {
	correo = strings.ToLower(strings.TrimSpace(correo))
	if correo == "" || strings.TrimSpace(nombre) == "" || len(clave) < 8 {
		return errors.New("correo, nombre y una contraseña de al menos 8 caracteres son obligatorios")
	}
	if rol == "" {
		rol = RolRRHH
	}
	if rol != RolRRHH && rol != RolPESV && rol != RolFisioterapeuta && rol != RolSIES24 && rol != RolSST {
		return fmt.Errorf("rol %q no válido: use %s, %s, %s, %s o %s", rol, RolRRHH, RolPESV, RolFisioterapeuta, RolSIES24, RolSST)
	}
	hash, err := HashClave(clave)
	if err != nil {
		return err
	}
	id, err := nuevoID()
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO usuarios (id, correo, nombre, cargo, rol, clave_hash, creado_en, actualizado_en)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE nombre = VALUES(nombre), cargo = VALUES(cargo), rol = VALUES(rol), clave_hash = VALUES(clave_hash),
		   activo = 1, intentos_fallidos = 0, bloqueado_hasta = NULL, actualizado_en = VALUES(actualizado_en)`,
		id, correo, strings.TrimSpace(nombre), strings.TrimSpace(cargo), rol, hash, ahora, ahora)
	return err
}

// IniciarSesion valida las credenciales y abre una sesión. Devuelve el token en claro (para la
// cookie); en la base solo queda su huella.
func (a *Almacen) IniciarSesion(ctx context.Context, correo, clave string) (Usuario, string, error) {
	correo = strings.ToLower(strings.TrimSpace(correo))
	var (
		id        []byte
		u         Usuario
		hash      string
		activo    bool
		fallidos  int
		bloqueado sql.NullTime
	)
	err := a.db.QueryRowContext(ctx,
		`SELECT id, correo, nombre, cargo, rol, clave_hash, activo, intentos_fallidos, bloqueado_hasta FROM usuarios WHERE correo = ?`, correo).
		Scan(&id, &u.Correo, &u.Nombre, &u.Cargo, &u.Rol, &hash, &activo, &fallidos, &bloqueado)
	if errors.Is(err, sql.ErrNoRows) {
		ClaveCoincide(clave, hashFicticio)
		return Usuario{}, "", ErrCredenciales
	}
	if err != nil {
		return Usuario{}, "", err
	}
	ahora := time.Now().UTC()
	if bloqueado.Valid && bloqueado.Time.After(ahora) {
		return Usuario{}, "", ErrCuentaBloqueada
	}
	if !ClaveCoincide(clave, hash) || !activo {
		if fallidos+1 >= maxIntentosFallidos {
			_, err = a.db.ExecContext(ctx, `UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = ? WHERE id = ?`, ahora.Add(bloqueoTrasFallos), id)
		} else {
			_, err = a.db.ExecContext(ctx, `UPDATE usuarios SET intentos_fallidos = intentos_fallidos + 1 WHERE id = ?`, id)
		}
		if err != nil {
			return Usuario{}, "", err
		}
		return Usuario{}, "", ErrCredenciales
	}

	crudo := make([]byte, 32)
	if _, err := rand.Read(crudo); err != nil {
		return Usuario{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(crudo)
	if _, err := a.db.ExecContext(ctx, `DELETE FROM sesiones WHERE expira_en < ?`, ahora); err != nil {
		return Usuario{}, "", err
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en) VALUES (?, ?, ?, ?)`,
		huellaToken(token), id, ahora, ahora.Add(DuracionSesion)); err != nil {
		return Usuario{}, "", err
	}
	if _, err := a.db.ExecContext(ctx, `UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = NULL, ultimo_acceso = ? WHERE id = ?`, ahora, id); err != nil {
		return Usuario{}, "", err
	}
	u.ID = idTexto(id)
	u.conCedula()
	return u, token, nil
}

// UsuarioDeSesion devuelve el usuario dueño de un token de sesión vigente.
func (a *Almacen) UsuarioDeSesion(ctx context.Context, token string) (Usuario, bool, error) {
	if token == "" {
		return Usuario{}, false, nil
	}
	var (
		id []byte
		u  Usuario
	)
	err := a.db.QueryRowContext(ctx,
		`SELECT u.id, u.correo, u.nombre, u.cargo, u.rol FROM sesiones s JOIN usuarios u ON u.id = s.usuario_id
		  WHERE s.token_hash = ? AND s.expira_en > ? AND u.activo = 1`, huellaToken(token), time.Now().UTC()).
		Scan(&id, &u.Correo, &u.Nombre, &u.Cargo, &u.Rol)
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, false, nil
	}
	if err != nil {
		return Usuario{}, false, err
	}
	u.ID = idTexto(id)
	u.conCedula()
	return u, true, nil
}

// CerrarSesion invalida el token.
func (a *Almacen) CerrarSesion(ctx context.Context, token string) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM sesiones WHERE token_hash = ?`, huellaToken(token))
	return err
}

// conCedula rellena la cédula de la cuenta de un candidato a partir de su correo interno.
func (u *Usuario) conCedula() {
	if u.Rol == RolCandidato {
		u.Cedula = strings.TrimSuffix(u.Correo, "@candidato.local")
	}
}

// CorreoDeCedula es el correo interno de la cuenta de un candidato: entra solo con su cédula, así que no hace falta
// su correo real (la tabla exige uno único).
func CorreoDeCedula(cedula string) string { return soloDigitos(cedula) + "@candidato.local" }

// CrearUsuarioCandidato da de alta (o renueva) la cuenta de quien confirmó su asistencia: entra solo con su cédula
// (que es también su contraseña) y únicamente ve la prueba de conocimiento (rol candidato).
func (a *Almacen) CrearUsuarioCandidato(ctx context.Context, postulacionID string) error {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	var cifrada []byte
	var nombre string
	err = a.db.QueryRowContext(ctx,
		`SELECT pe.cedula_cifrada, COALESCE(pf.nombre, '') FROM postulaciones po
		   JOIN personas pe ON pe.id = po.persona_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		  WHERE po.id = ?`, postulacion).Scan(&cifrada, &nombre)
	if err != nil {
		return err
	}
	cedula, err := a.claves.Descifrar(cifrada)
	if err != nil {
		return fmt.Errorf("no se pudo descifrar la cédula: %w", err)
	}
	cedula = soloDigitos(cedula)
	if len(cedula) < 6 {
		return errors.New("falta la cédula para crear la cuenta del candidato")
	}
	correo := CorreoDeCedula(cedula)
	if strings.TrimSpace(nombre) == "" {
		nombre = cedula
	}
	hash, err := HashClave(cedula)
	if err != nil {
		return err
	}
	id, err := nuevoID()
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	// El correo interno solo lo usan cuentas de candidato; el IF protege cualquier otra cuenta que lo tuviera.
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO usuarios (id, correo, nombre, cargo, rol, postulacion_id, clave_hash, creado_en, actualizado_en)
		 VALUES (?, ?, ?, 'Candidato', 'candidato', ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   nombre = IF(rol = 'candidato', VALUES(nombre), nombre),
		   postulacion_id = IF(rol = 'candidato', VALUES(postulacion_id), postulacion_id),
		   clave_hash = IF(rol = 'candidato', VALUES(clave_hash), clave_hash),
		   activo = IF(rol = 'candidato', 1, activo),
		   actualizado_en = IF(rol = 'candidato', VALUES(actualizado_en), actualizado_en)`,
		id, correo, strings.TrimSpace(nombre), postulacion, hash, ahora, ahora)
	return err
}
