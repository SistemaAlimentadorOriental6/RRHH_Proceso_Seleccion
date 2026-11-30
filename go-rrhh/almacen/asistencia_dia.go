package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// LicenciaCategoria es una categoría de la licencia de conducción, con su vencimiento según el RUNT.
type LicenciaCategoria struct {
	Categoria        string `json:"categoria"`
	FechaVencimiento string `json:"fecha_vencimiento,omitempty"` // AAAA-MM-DD
}

// PersonaAsistencia es quien confirmó su cita para un día, con los datos que necesita la prueba de conducción.
// Los campos que no se conocen salen en null (o en lista vacía), nunca inventados.
type PersonaAsistencia struct {
	PostulacionID              string              `json:"postulacion_id"`
	Fecha                      string              `json:"fecha,omitempty"` // AAAA-MM-DD, la de la cita
	Hora                       string              `json:"hora"`            // HH:MM
	Nombre                     string              `json:"nombre"`
	Cedula                     string              `json:"cedula"`
	Telefono                   string              `json:"telefono,omitempty"`
	Edad                       *int                `json:"edad"`
	FotoURL                    string              `json:"foto_url,omitempty"`
	Licencias                  []LicenciaCategoria `json:"licencias"`
	ExperienciaConduccionMeses *int                `json:"experiencia_conduccion_meses"`
	EmpresasConduccion         []string            `json:"empresas_conduccion"`
	VacanteID                  string              `json:"vacante_id"`
	VacanteTitulo              string              `json:"vacante_titulo"`
}

// Asistentes lista a quienes confirmaron su cita entre f.Desde y f.Hasta (AAAA-MM-DD), por día y hora; con
// f.Postulacion, solo a esa persona (sin fechas, en cualquier día). Sin detalle omite teléfono y licencias, que cuestan consultas por persona.
func (a *Almacen) Asistentes(ctx context.Context, f FiltroPersonas, detalle bool) ([]PersonaAsistencia, error) {
	donde, args := `c.estado = ?`, []any{CitConfirmada}
	if f.Desde != "" {
		donde, args = donde+` AND c.fecha_cita BETWEEN ? AND ?`, append(args, f.Desde, f.Hasta)
	}
	if f.Postulacion != "" {
		id, _ := idBytes(f.Postulacion)
		donde, args = donde+` AND po.id = ?`, append(args, id)
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, DATE_FORMAT(c.fecha_cita, '%Y-%m-%d'), TIME_FORMAT(c.hora_cita, '%H:%i'), COALESCE(pf.nombre, ''), pe.cedula_cifrada, pf.edad, pf.url_foto,
		        (SELECT dd.fecha_nacimiento_cifrada FROM datos_declarados dd
		          WHERE dd.postulacion_id = po.id ORDER BY dd.id DESC LIMIT 1),
		        o.id_computrabajo, o.titulo, ia.experiencia_conduccion_meses, ia.sintesis
		   FROM citaciones c
		   JOIN postulaciones po ON po.id = c.postulacion_id
		   JOIN personas pe ON pe.id = po.persona_id
		   JOIN ofertas o ON o.id = po.oferta_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		   LEFT JOIN evaluaciones_ia ia ON ia.postulacion_id = po.id AND ia.vigente = 1
		  WHERE `+donde+`
		  ORDER BY c.fecha_cita, c.hora_cita, pf.nombre`, args...)
	if err != nil {
		return nil, traducirCitacion(err)
	}

	type fila struct {
		postulacion, cedulaCifrada, nacimientoCifrado, sintesis []byte
		fecha, hora, nombre, idVacante, vacante                   string
		edadFicha, expMeses                                     sql.NullInt64
		fotoURL                                                 sql.NullString
	}
	var leidas []fila
	for filas.Next() {
		var f fila
		if err := filas.Scan(&f.postulacion, &f.fecha, &f.hora, &f.nombre, &f.cedulaCifrada, &f.edadFicha, &f.fotoURL,
			&f.nacimientoCifrado, &f.idVacante, &f.vacante, &f.expMeses, &f.sintesis); err != nil {
			filas.Close()
			return nil, err
		}
		leidas = append(leidas, f)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()

	lista := []PersonaAsistencia{}
	for _, f := range leidas {
		p := PersonaAsistencia{
			PostulacionID: idTexto(f.postulacion),
			Fecha:         f.fecha,
			Hora:          f.hora,
			Nombre:        f.nombre,
			FotoURL:       f.fotoURL.String,
			Licencias:     []LicenciaCategoria{},
			VacanteID:     f.idVacante,
			VacanteTitulo: f.vacante,
		}
		if p.Cedula, err = a.claves.Descifrar(f.cedulaCifrada); err != nil {
			return nil, err
		}
		p.Edad = a.edadDeFicha(f.edadFicha, f.nacimientoCifrado)
		if detalle {
			contacto, err := a.contacto(ctx, a.db, f.postulacion)
			if err != nil {
				return nil, err
			}
			p.Telefono = contacto.Telefono
			if p.Licencias, err = a.licenciasVigentes(ctx, f.postulacion); err != nil {
				return nil, err
			}
		}
		if f.expMeses.Valid {
			meses := int(f.expMeses.Int64)
			p.ExperienciaConduccionMeses = &meses
		}
		p.EmpresasConduccion = empresasDeConduccion(f.sintesis)
		lista = append(lista, p)
	}
	return lista, nil
}

// edadDeFicha usa la fecha de nacimiento declarada si la hay, y si no la edad de la ficha (misma regla que
// candidatosDonde).
func (a *Almacen) edadDeFicha(edadFicha sql.NullInt64, nacimientoCifrado []byte) *int {
	var edad *int
	if edadFicha.Valid && edadFicha.Int64 > 0 {
		e := int(edadFicha.Int64)
		edad = &e
	}
	if len(nacimientoCifrado) > 0 {
		if texto, err := a.claves.Descifrar(nacimientoCifrado); err == nil {
			if nacimiento, err := time.Parse("2006-01-02", texto); err == nil {
				e := edadEn(nacimiento, time.Now().UTC())
				edad = &e
			}
		}
	}
	return edad
}

// licenciasVigentes lee las categorías de la última consulta al RUNT que salió bien.
func (a *Almacen) licenciasVigentes(ctx context.Context, postulacion []byte) ([]LicenciaCategoria, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT lc.categoria, IFNULL(DATE_FORMAT(lc.fecha_vencimiento, '%Y-%m-%d'), '')
		   FROM validaciones v
		   JOIN runt_licencias rl ON rl.validacion_id = v.id
		   JOIN licencia_categorias lc ON lc.licencia_id = rl.id
		  WHERE v.postulacion_id = ? AND v.fuente_codigo = 'runt' AND v.resultado = 'ok'
		    AND v.id = (SELECT v2.id FROM validaciones v2
		                 WHERE v2.postulacion_id = ? AND v2.fuente_codigo = 'runt' AND v2.resultado = 'ok'
		                 ORDER BY v2.consultado_en DESC LIMIT 1)
		  ORDER BY lc.categoria`, postulacion, postulacion)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []LicenciaCategoria{}
	for filas.Next() {
		var l LicenciaCategoria
		if err := filas.Scan(&l.Categoria, &l.FechaVencimiento); err != nil {
			return nil, err
		}
		lista = append(lista, l)
	}
	return lista, filas.Err()
}

// empresasDeConduccion saca de la evaluación de la IA las empresas donde el candidato trabajó como conductor,
// sin repetir. Si no hay evaluación, la lista sale vacía.
func empresasDeConduccion(sintesis []byte) []string {
	lista := []string{}
	if len(sintesis) == 0 {
		return lista
	}
	var ev modelos.EvaluacionIA
	if err := json.Unmarshal(sintesis, &ev); err != nil {
		return lista
	}
	vistas := map[string]bool{}
	for _, e := range ev.Experiencia {
		if e.Empresa == "" || !utilidades.EsCargoDeConduccion(e.Cargo) || vistas[e.Empresa] {
			continue
		}
		vistas[e.Empresa] = true
		lista = append(lista, e.Empresa)
	}
	return lista
}
