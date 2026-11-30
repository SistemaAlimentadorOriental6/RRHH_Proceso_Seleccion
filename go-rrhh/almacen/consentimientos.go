package almacen

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"time"
)

// LugarConsentimiento es el lugar fijo del formato de consentimiento informado.
const LugarConsentimiento = "Medellín"

const (
	prefijoFirmaPNG = "data:image/png;base64,"
	maxFirmaPNG     = 512 << 10
)

var regexCedulaConsentimiento = regexp.MustCompile(`^\d{5,12}$`)

// EnvioConsentimiento es el formato tal como llega de la pantalla. La firma es un PNG en data URL.
type EnvioConsentimiento struct {
	Fecha         string `json:"fecha"` // AAAA-MM-DD
	Nombre        string `json:"nombre"`
	Cedula        string `json:"cedula"`
	Proposito     string `json:"proposito"` // "ingreso" u "otro"
	PropositoOtro string `json:"proposito_otro"`
	Acepta        bool   `json:"acepta"`
	Firma         string `json:"firma"`
}

// ConsentimientoInformado es el formato ya firmado.
type ConsentimientoInformado struct {
	ID            string    `json:"id"`
	Lugar         string    `json:"lugar"`
	Fecha         string    `json:"fecha"`
	Nombre        string    `json:"nombre"`
	Cedula        string    `json:"cedula"`
	Proposito     string    `json:"proposito"`
	PropositoOtro string    `json:"proposito_otro,omitempty"`
	URLPDF        string    `json:"url_pdf,omitempty"`
	Firma         string    `json:"firma,omitempty"` // solo registros heredados previos a S3
	FirmadoEn     time.Time `json:"firmado_en"`
}

// GuardarConsentimiento registra el consentimiento guardando la URL del PDF en Amazon S3 (nunca el binario de la imagen).
// Si esa cédula ya lo había firmado no se guarda otro: devuelve el primero (doble clic, reintento).
func (a *Almacen) GuardarConsentimiento(ctx context.Context, usuarioID string, e EnvioConsentimiento, urlPDF string) (ConsentimientoInformado, error) {
	if _, err := ValidarEnvioConsentimiento(&e); err != nil {
		return ConsentimientoInformado{}, err
	}
	urlPDF = strings.TrimSpace(urlPDF)
	if urlPDF == "" {
		return ConsentimientoInformado{}, errors.New("falta la URL de S3 del consentimiento informado")
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return ConsentimientoInformado{}, err
	}
	// La cuenta de candidato tiene su postulación; la de RRHH no (queda en NULL).
	var postulacion []byte
	if err := a.db.QueryRowContext(ctx, `SELECT postulacion_id FROM usuarios WHERE id = ?`, cuenta).Scan(&postulacion); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ConsentimientoInformado{}, err
	}
	cifrada, err := a.claves.Cifrar(e.Cedula)
	if err != nil {
		return ConsentimientoInformado{}, err
	}
	id, err := nuevoID()
	if err != nil {
		return ConsentimientoInformado{}, err
	}
	var otro any
	if e.Proposito == "otro" {
		otro = e.PropositoOtro
	}
	// La clave única de la cédula evita la segunda fila; ON DUPLICATE KEY deja la primera tal cual.
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO consentimientos_informados
		   (id, usuario_id, postulacion_id, lugar, fecha, nombre, cedula_hmac, cedula_cifrada, proposito, proposito_otro, firma, firmado_en)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE id = id`,
		id, cuenta, postulacion, LugarConsentimiento, e.Fecha, e.Nombre, a.claves.Pseudonimo(e.Cedula), cifrada,
		e.Proposito, otro, urlPDF, time.Now().UTC())
	if err != nil {
		return ConsentimientoInformado{}, err
	}
	guardado, err := a.ConsentimientoDe(ctx, e.Cedula)
	if err != nil {
		return ConsentimientoInformado{}, err
	}
	if guardado == nil {
		return ConsentimientoInformado{}, errors.New("el consentimiento se guardó pero no se pudo volver a leer")
	}
	return *guardado, nil
}

// ConsentimientoDe devuelve el consentimiento firmado con esa cédula, o nil si no hay.
func (a *Almacen) ConsentimientoDe(ctx context.Context, cedula string) (*ConsentimientoInformado, error) {
	lista, err := a.leerConsentimientos(ctx, `cedula_hmac = ?`, a.claves.Pseudonimo(strings.TrimSpace(cedula)))
	if err != nil || len(lista) == 0 {
		return nil, err
	}
	return &lista[0], nil
}

// ConsentimientoPorID devuelve el consentimiento con ese id, o nil si no existe.
func (a *Almacen) ConsentimientoPorID(ctx context.Context, id string) (*ConsentimientoInformado, error) {
	idBin, err := idBytes(id)
	if err != nil {
		return nil, nil
	}
	lista, err := a.leerConsentimientos(ctx, `id = ?`, idBin)
	if err != nil || len(lista) == 0 {
		return nil, err
	}
	return &lista[0], nil
}

// ListarConsentimientos devuelve todos los consentimientos firmados, los más recientes primero.
func (a *Almacen) ListarConsentimientos(ctx context.Context, f FiltroPersonas) ([]ConsentimientoInformado, error) {
	donde, args, err := a.sobreCedulas(ctx, f, "cedula_hmac")
	if err != nil {
		return nil, err
	}
	return a.leerConsentimientos(ctx, donde, args...)
}

// leerConsentimientos carga los consentimientos que cumplen la condición (solo se pasan constantes del código).
func (a *Almacen) leerConsentimientos(ctx context.Context, condicion string, args ...any) ([]ConsentimientoInformado, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT id, lugar, DATE_FORMAT(fecha, '%Y-%m-%d'), nombre, cedula_cifrada, proposito, proposito_otro, firma, firmado_en
		   FROM consentimientos_informados WHERE `+condicion+` ORDER BY firmado_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []ConsentimientoInformado{}
	for filas.Next() {
		var (
			id, cifrada, firma []byte
			otro               sql.NullString
			c                  ConsentimientoInformado
		)
		if err := filas.Scan(&id, &c.Lugar, &c.Fecha, &c.Nombre, &cifrada, &c.Proposito, &otro, &firma, &c.FirmadoEn); err != nil {
			return nil, err
		}
		if c.Cedula, err = a.claves.Descifrar(cifrada); err != nil {
			return nil, err
		}
		c.ID = idTexto(id)
		c.PropositoOtro = otro.String
		if bytes.HasPrefix(firma, []byte("\x89PNG\r\n\x1a\n")) {
			c.Firma = prefijoFirmaPNG + base64.StdEncoding.EncodeToString(firma)
		} else {
			c.URLPDF = strings.TrimSpace(string(firma))
		}
		lista = append(lista, c)
	}
	return lista, filas.Err()
}

// FirmaPNG devuelve los bytes PNG de la firma (la firma se guarda y se entrega como data URL).
func (c ConsentimientoInformado) FirmaPNG() []byte {
	b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(c.Firma, prefijoFirmaPNG))
	return b
}

// ValidarEnvioConsentimiento limpia el envío y devuelve la firma ya decodificada (PNG).
func ValidarEnvioConsentimiento(e *EnvioConsentimiento) ([]byte, error) {
	e.Nombre = strings.Join(strings.Fields(e.Nombre), " ")
	e.Cedula = strings.TrimSpace(e.Cedula)
	e.PropositoOtro = strings.TrimSpace(e.PropositoOtro)
	if _, err := time.Parse("2006-01-02", e.Fecha); err != nil {
		return nil, ErrPruebaInvalida{"La fecha no es válida."}
	}
	if n := len([]rune(e.Nombre)); n < 3 || n > 200 {
		return nil, ErrPruebaInvalida{"Escribe el nombre completo."}
	}
	if !regexCedulaConsentimiento.MatchString(e.Cedula) {
		return nil, ErrPruebaInvalida{"La cédula debe tener solo números (5 a 12 dígitos)."}
	}
	switch e.Proposito {
	case "ingreso":
	case "otro":
		if n := len([]rune(e.PropositoOtro)); n < 3 || n > 120 {
			return nil, ErrPruebaInvalida{"Indica cuál es el otro requisito."}
		}
	default:
		return nil, ErrPruebaInvalida{"Indica para qué es el requisito."}
	}
	if !e.Acepta {
		return nil, ErrPruebaInvalida{"Debes aceptar el consentimiento informado."}
	}
	if !strings.HasPrefix(e.Firma, prefijoFirmaPNG) {
		return nil, ErrPruebaInvalida{"Falta la firma."}
	}
	firma, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(e.Firma, prefijoFirmaPNG))
	if err != nil || !bytes.HasPrefix(firma, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, ErrPruebaInvalida{"La firma no es una imagen válida."}
	}
	if len(firma) > maxFirmaPNG {
		return nil, ErrPruebaInvalida{"La firma es demasiado grande."}
	}
	return firma, nil
}
