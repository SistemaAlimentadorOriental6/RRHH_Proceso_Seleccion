package almacen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrFormularioYaRegistrado indica que la cédula ya tiene su formulario de selección.
var ErrFormularioYaRegistrado = errors.New("el formulario de selección de esta persona ya fue diligenciado")

var (
	regexCedulaFormulario  = regexp.MustCompile(`^\d{5,12}$`)
	regexCelularFormulario = regexp.MustCompile(`^\+?\d{7,15}$`)
	regexCorreoFormulario  = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// obligatoriosFormulario son las preguntas que siempre se responden. Las que dependen de otra se revisan aparte.
var obligatoriosFormulario = []string{
	"numero_identificacion", "departamento_expedicion", "ciudad_expedicion", "fecha_expedicion", "fecha_nacimiento",
	"departamento_nacimiento", "ciudad_nacimiento", "rh", "primer_apellido", "primer_nombre", "nombres_completos",
	"estado_civil", "genero", "orientacion", "victima_conflicto", "grupo_etnico", "discapacidad", "cargo", "celular",
	"correo", "direccion", "barrio", "estrato", "departamento_residencia", "ciudad_residencia", "formacion", "estudia",
	"transporte", "licencia", "comparendos", "cuanto_debe", "acuerdo_pago", "con_quien_vive", "tiene_hijos",
	"como_se_entero", "eps", "fondo_pension", "enfermedad", "medicamento", "cirugia", "talla_camisa", "talla_pantalon",
	"talla_botas", "familiares_sao6",
}

// booleanosFormulario son las preguntas de Sí / No (se guardan como 1 o 0).
var booleanosFormulario = []string{
	"grupo_etnico", "discapacidad", "estudia", "licencia", "comparendos", "tiene_hijos", "enfermedad", "medicamento",
	"cirugia", "familiares_sao6",
}

// opcionesFormulario son las listas fijas del formulario. Cargo, EPS y fondos viven en su catálogo de la base.
// shortcut: estas listas también están en frontend/src/dominios/seleccion/modelos/formularioSeleccion.ts; si cambian, cambiar ambas.
var opcionesFormulario = map[string][]string{
	"rh":                {"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"},
	"estado_civil":      {"Soltero(a)", "Casado(a)", "Unión libre", "Divorciado(a)", "Viudo(a)"},
	"genero":            {"Femenino", "Masculino", "No binario", "Trans"},
	"orientacion":       {"Heterosexual", "Homosexual", "Bisexual", "Prefiero no responder", "Otro"},
	"victima_conflicto": {"Sí", "No", "Prefiero no responder"},
	"discapacidad_tipo": {"Física", "Sensorial", "Intelectual", "Psicosocial", "Múltiple", "Otro"},
	"formacion":         {"Primaria", "Bachillerato", "Técnico", "Tecnólogo", "Profesional", "Especialización o posgrado", "Ninguna"},
	"transporte":        {"Bicicleta", "Moto", "Carro", "Transporte público"},
	"tipo_licencia":     {"C2", "C3", "Otro"},
	"cuanto_debe":       {"Más de un millón", "Menos de un millón", "No aplica"},
	"acuerdo_pago":      {"Sí", "No", "No aplica"},
	"como_se_entero":    {"Recomendado por alguien", "Redes sociales", "Portal de empleo", "Página web de SAO6", "Otro"},
	"talla_camisa":      {"XS", "S", "M", "L", "XL", "XXL"},
}

const (
	textoRecomendado = "Recomendado por alguien"
	textoOtro        = "Otro"
)

// insercion arma el INSERT con las columnas y valores en el mismo orden.
type insercion struct {
	columnas []string
	valores  []any
}

func (i *insercion) agregar(columna string, valor any) {
	i.columnas = append(i.columnas, columna)
	i.valores = append(i.valores, valor)
}

func (i *insercion) sql() string {
	marcas := strings.TrimSuffix(strings.Repeat("?, ", len(i.columnas)), ", ")
	return `INSERT INTO formularios_seleccion (` + strings.Join(i.columnas, ", ") + `) VALUES (` + marcas + `)
	        ON DUPLICATE KEY UPDATE id = id`
}

func valorDe(r map[string]string, clave string) string { return strings.TrimSpace(r[clave]) }

// si dice si la respuesta de `clave` es una de `valores`. Lo que depende de algo que no se cumple no se guarda.
func si(r map[string]string, clave string, valores ...string) bool {
	actual := valorDe(r, clave)
	for _, v := range valores {
		if actual == v {
			return true
		}
	}
	return false
}

// opcional devuelve el texto, o NULL si está vacío o no aplica.
func opcional(r map[string]string, clave string, aplica bool) any {
	if t := valorDe(r, clave); aplica && t != "" {
		return t
	}
	return nil
}

func bit(r map[string]string, clave string) int {
	if si(r, clave, "Sí") {
		return 1
	}
	return 0
}

func contiene(lista []string, valor string) bool {
	for _, v := range lista {
		if v == valor {
			return true
		}
	}
	return false
}

// validarFormularioSeleccion revisa las respuestas antes de tocar la base y devuelve la edad calculada.
func validarFormularioSeleccion(r map[string]string) (int, error) {
	for _, clave := range obligatoriosFormulario {
		if valorDe(r, clave) == "" {
			return 0, ErrPruebaInvalida{fmt.Sprintf("Falta responder %s.", clave)}
		}
	}
	for clave, opciones := range opcionesFormulario {
		if v := valorDe(r, clave); v != "" && !contiene(opciones, v) {
			return 0, ErrPruebaInvalida{fmt.Sprintf("La respuesta de %s no es válida.", clave)}
		}
	}
	for _, clave := range booleanosFormulario {
		if v := valorDe(r, clave); v != "Sí" && v != "No" {
			return 0, ErrPruebaInvalida{fmt.Sprintf("La respuesta de %s debe ser Sí o No.", clave)}
		}
	}
	if v := valorDe(r, "certificado_discapacidad"); v != "" && v != "Sí" && v != "No" {
		return 0, ErrPruebaInvalida{"La respuesta del certificado de discapacidad debe ser Sí o No."}
	}
	if !regexCedulaFormulario.MatchString(valorDe(r, "numero_identificacion")) {
		return 0, ErrPruebaInvalida{"La cédula debe tener solo números (5 a 12 dígitos)."}
	}
	if !regexCelularFormulario.MatchString(valorDe(r, "celular")) {
		return 0, ErrPruebaInvalida{"El celular no es válido."}
	}
	if !regexCorreoFormulario.MatchString(valorDe(r, "correo")) {
		return 0, ErrPruebaInvalida{"El correo no es válido."}
	}
	for _, clave := range []string{"fecha_expedicion", "fecha_nacimiento"} {
		if _, err := time.Parse("2006-01-02", valorDe(r, clave)); err != nil {
			return 0, ErrPruebaInvalida{fmt.Sprintf("La fecha de %s no es válida.", clave)}
		}
	}
	nacimiento, _ := time.Parse("2006-01-02", valorDe(r, "fecha_nacimiento"))
	edad := edadEn(nacimiento, time.Now().UTC())
	if edad < 16 || edad > 99 {
		return 0, ErrPruebaInvalida{"La edad debe estar entre 16 y 99 años."}
	}
	if estrato, err := strconv.Atoi(valorDe(r, "estrato")); err != nil || estrato < 1 || estrato > 6 {
		return 0, ErrPruebaInvalida{"El estrato debe ser de 1 a 6."}
	}
	if !entre(r, "talla_pantalon", 20, 60) || !entre(r, "talla_botas", 30, 50) {
		return 0, ErrPruebaInvalida{"La talla de pantalón o de botas no es válida."}
	}
	if si(r, "tiene_hijos", "Sí") && !entre(r, "cuantos_hijos", 1, 20) {
		return 0, ErrPruebaInvalida{"Indica cuántos hijos tiene (de 1 a 20)."}
	}
	if si(r, "licencia", "Sí") && valorDe(r, "tipo_licencia") == "" {
		return 0, ErrPruebaInvalida{"Indica el tipo de licencia."}
	}
	if si(r, "como_se_entero", textoRecomendado) && valorDe(r, "recomendado_por") == "" {
		return 0, ErrPruebaInvalida{"Indica quién lo recomendó."}
	}
	if v := valorDe(r, "vigencia_licencia"); v != "" {
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return 0, ErrPruebaInvalida{"La vigencia de la licencia no es válida."}
		}
	}
	return edad, nil
}

func entre(r map[string]string, clave string, minimo, maximo int) bool {
	n, err := strconv.Atoi(valorDe(r, clave))
	return err == nil && n >= minimo && n <= maximo
}

// construirInsercion arma las columnas de la respuesta. Las preguntas que no aplican salen en NULL.
func construirInsercion(r map[string]string, edad int) insercion {
	var ins insercion
	licencia := si(r, "licencia", "Sí")
	hijos := si(r, "tiene_hijos", "Sí")
	discapacidad := si(r, "discapacidad", "Sí")
	grupoEtnico := si(r, "grupo_etnico", "Sí")
	estudia := si(r, "estudia", "Sí")
	enfermedad := si(r, "enfermedad", "Sí")
	medicamento := si(r, "medicamento", "Sí")
	cirugia := si(r, "cirugia", "Sí")
	recomendado := si(r, "como_se_entero", textoRecomendado)

	ins.agregar("edad", edad)
	for _, c := range []string{"primer_apellido", "primer_nombre", "nombres_completos", "departamento_expedicion",
		"ciudad_expedicion", "departamento_nacimiento", "ciudad_nacimiento", "rh", "estado_civil", "genero",
		"orientacion", "victima_conflicto", "cargo", "celular", "correo", "direccion", "barrio",
		"departamento_residencia", "ciudad_residencia", "formacion", "transporte", "cuanto_debe", "acuerdo_pago",
		"con_quien_vive", "como_se_entero", "eps", "fondo_pension", "talla_camisa", "fecha_expedicion", "fecha_nacimiento"} {
		ins.agregar(c, valorDe(r, c))
	}
	ins.agregar("estrato", valorDe(r, "estrato"))
	ins.agregar("talla_pantalon", valorDe(r, "talla_pantalon"))
	ins.agregar("talla_botas", valorDe(r, "talla_botas"))
	for _, c := range booleanosFormulario {
		ins.agregar(c, bit(r, c))
	}

	ins.agregar("segundo_apellido", opcional(r, "segundo_apellido", true))
	ins.agregar("segundo_nombre", opcional(r, "segundo_nombre", true))
	ins.agregar("orientacion_otro", opcional(r, "orientacion_otro", si(r, "orientacion", textoOtro)))
	ins.agregar("grupo_etnico_cual", opcional(r, "grupo_etnico_cual", grupoEtnico))
	ins.agregar("discapacidad_tipo", opcional(r, "discapacidad_tipo", discapacidad))
	ins.agregar("discapacidad_otro", opcional(r, "discapacidad_otro", discapacidad && si(r, "discapacidad_tipo", textoOtro)))
	if discapacidad && valorDe(r, "certificado_discapacidad") != "" {
		ins.agregar("certificado_discapacidad", bit(r, "certificado_discapacidad"))
	} else {
		ins.agregar("certificado_discapacidad", nil)
	}
	ins.agregar("cargo_otro", opcional(r, "cargo_otro", si(r, "cargo", textoOtro)))
	ins.agregar("estudia_detalle", opcional(r, "estudia_detalle", estudia))
	ins.agregar("tipo_licencia", opcional(r, "tipo_licencia", licencia))
	ins.agregar("tipo_licencia_otro", opcional(r, "tipo_licencia_otro", licencia && si(r, "tipo_licencia", textoOtro)))
	ins.agregar("vigencia_licencia", opcional(r, "vigencia_licencia", licencia && si(r, "tipo_licencia", "C2", "C3")))
	ins.agregar("cuantos_hijos", opcional(r, "cuantos_hijos", hijos))
	ins.agregar("como_se_entero_otro", opcional(r, "como_se_entero_otro", si(r, "como_se_entero", textoOtro)))
	ins.agregar("recomendado_por", opcional(r, "recomendado_por", recomendado))
	ins.agregar("eps_otro", opcional(r, "eps_otro", si(r, "eps", textoOtro)))
	ins.agregar("enfermedad_cual", opcional(r, "enfermedad_cual", enfermedad))
	ins.agregar("medicamento_cual", opcional(r, "medicamento_cual", medicamento))
	ins.agregar("cirugia_cual", opcional(r, "cirugia_cual", cirugia))
	return ins
}

// GuardarFormularioSeleccion valida y guarda el formulario. usuarioID es la cuenta que lo diligencia; si tiene
// postulación, el formulario queda enlazado a ella. Devuelve el id del formulario.
func (a *Almacen) GuardarFormularioSeleccion(ctx context.Context, usuarioID string, r map[string]string) (string, error) {
	edad, err := validarFormularioSeleccion(r)
	if err != nil {
		return "", err
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return "", err
	}
	postulacion, err := a.postulacionDeCuenta(ctx, usuarioID)
	if err != nil {
		return "", err
	}
	id, err := nuevoID()
	if err != nil {
		return "", err
	}
	cedula := valorDe(r, "numero_identificacion")
	cifrada, err := a.claves.Cifrar(cedula)
	if err != nil {
		return "", err
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := verificarCatalogosFormulario(ctx, tx, r); err != nil {
		return "", err
	}

	// Se guardan los nombres de departamento y ciudad, no los códigos de DIVIPOLA.
	nombres, err := nombresDeUbicacion(ctx, tx, r)
	if err != nil {
		return "", err
	}
	ins := construirInsercion(nombres, edad)
	var postulacionValor any
	if postulacion != nil {
		postulacionValor = postulacion
	}
	// Se agregan al principio para que la fila quede en el mismo orden que las columnas de arriba.
	ins.columnas = append([]string{"id", "postulacion_id", "registrado_por", "cedula_hmac", "cedula_cifrada", "registrado_en"}, ins.columnas...)
	ins.valores = append([]any{id, postulacionValor, cuenta, a.claves.Pseudonimo(cedula), cifrada, time.Now().UTC()}, ins.valores...)

	res, err := tx.ExecContext(ctx, ins.sql(), ins.valores...)
	if err != nil {
		return "", err
	}
	if filas, err := res.RowsAffected(); err != nil {
		return "", err
	} else if filas == 0 {
		return "", ErrFormularioYaRegistrado
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return idTexto(id), nil
}

// verificarCatalogosFormulario revisa que cargo, EPS, fondo, departamentos y municipios existan en la base, y que cada
// municipio pertenezca al departamento elegido.
func verificarCatalogosFormulario(ctx context.Context, tx *sql.Tx, r map[string]string) error {
	catalogos := []struct{ tabla, clave, nombre string }{
		{"cargos_seleccion", "cargo", "el cargo"},
		{"eps_seleccion", "eps", "la EPS"},
		{"fondos_pension", "fondo_pension", "el fondo de pensión"},
	}
	for _, c := range catalogos {
		existe, err := existeFila(ctx, tx, fmt.Sprintf(`SELECT 1 FROM %s WHERE nombre = ? LIMIT 1`, c.tabla), valorDe(r, c.clave))
		if err != nil {
			return err
		}
		if !existe {
			return ErrPruebaInvalida{fmt.Sprintf("Elige %s de la lista.", c.nombre)}
		}
	}
	pares := []struct{ departamento, ciudad, nombre string }{
		{"departamento_expedicion", "ciudad_expedicion", "de expedición de la cédula"},
		{"departamento_nacimiento", "ciudad_nacimiento", "de nacimiento"},
		{"departamento_residencia", "ciudad_residencia", "de residencia"},
	}
	for _, p := range pares {
		existe, err := existeFila(ctx, tx, `SELECT 1 FROM departamentos WHERE codigo = ? LIMIT 1`, valorDe(r, p.departamento))
		if err != nil {
			return err
		}
		if !existe {
			return ErrPruebaInvalida{fmt.Sprintf("El departamento %s no está en la lista. Carga DIVIPOLA (-cargar-divipola).", p.nombre)}
		}
		var departamentoDeCiudad string
		err = tx.QueryRowContext(ctx, `SELECT departamento_codigo FROM municipios WHERE codigo = ?`, valorDe(r, p.ciudad)).Scan(&departamentoDeCiudad)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPruebaInvalida{fmt.Sprintf("La ciudad %s no está en la lista. Carga DIVIPOLA (-cargar-divipola).", p.nombre)}
		}
		if err != nil {
			return err
		}
		if departamentoDeCiudad != valorDe(r, p.departamento) {
			return ErrPruebaInvalida{fmt.Sprintf("La ciudad %s no corresponde al departamento elegido.", p.nombre)}
		}
	}
	return nil
}

// nombresDeUbicacion copia las respuestas cambiando el código de departamento y de ciudad por su nombre en el catálogo.
func nombresDeUbicacion(ctx context.Context, tx *sql.Tx, r map[string]string) (map[string]string, error) {
	nombres := make(map[string]string, len(r))
	for clave, valor := range r {
		nombres[clave] = valor
	}
	pares := []struct{ departamento, ciudad string }{
		{"departamento_expedicion", "ciudad_expedicion"},
		{"departamento_nacimiento", "ciudad_nacimiento"},
		{"departamento_residencia", "ciudad_residencia"},
	}
	for _, p := range pares {
		var nombreDepartamento, nombreCiudad string
		if err := tx.QueryRowContext(ctx, `SELECT nombre FROM departamentos WHERE codigo = ?`, valorDe(r, p.departamento)).Scan(&nombreDepartamento); err != nil {
			return nil, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT nombre FROM municipios WHERE codigo = ?`, valorDe(r, p.ciudad)).Scan(&nombreCiudad); err != nil {
			return nil, err
		}
		nombres[p.departamento] = nombreDepartamento
		nombres[p.ciudad] = nombreCiudad
	}
	return nombres, nil
}

func existeFila(ctx context.Context, tx *sql.Tx, consulta string, args ...any) (bool, error) {
	var uno int
	err := tx.QueryRowContext(ctx, consulta, args...).Scan(&uno)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
