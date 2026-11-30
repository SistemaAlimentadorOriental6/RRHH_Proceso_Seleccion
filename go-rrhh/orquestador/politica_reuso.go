package orquestador

import (
	"encoding/json"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// MaxReintentosTecnicos es el tope de reintentos automáticos por fallos transitorios de portales o red.
const MaxReintentosTecnicos = 3

// AccionReuso indica qué estrategia aplicar a un candidato ya registrado en la vacante.
type AccionReuso string

const (
	AccionReutilizarCompleto       AccionReuso = "reutilizar_completo"
	AccionReintentarEtapasFallidas AccionReuso = "reintentar_etapas_fallidas"
	AccionReanalizarTodo           AccionReuso = "reanalizar_todo"
	AccionOmitirPorBackoff         AccionReuso = "omitir_por_backoff"
)

// DecisionReuso agrupa la acción decidida por PoliticaReusoAnalisis y su motivo legible.
type DecisionReuso struct {
	Accion AccionReuso
	Motivo string
}

// PoliticaReusoAnalisis encapsula las reglas puras para decidir si un candidato previo se reutiliza,
// se reintenta parcialmente (solo etapas fallidas), se omite por backoff o se reanaliza completo.
type PoliticaReusoAnalisis struct {
	MaxReintentos int
}

// Evaluar aplica la política de reuso sin efectos secundarios. Nunca invalida dictámenes por falta de capturas.
func (p PoliticaReusoAnalisis) Evaluar(c *modelos.Candidato, opts OpcionesAnalisis, ahora time.Time) DecisionReuso {
	if c != nil {
		conCedula := len(soloDigitos(c.Cedula)) >= 6
		// Quien ya quedó omitido, o ya tiene dictamen con su cédula, no se vuelve a validar ni forzando.
		if c.Omision != nil || (conCedula && dictamenCerrado(c)) {
			return DecisionReuso{Accion: AccionReutilizarCompleto}
		}
		if opts.Forzar && conCedula {
			// Una cédula sin confirmar o datos por revisar solo salen por su revisión, no forzando.
			if c.EstadoProceso == modelos.EstadoIdentidadEnRevision || c.EstadoProceso == modelos.EstadoDatosRecibidos ||
				c.TipoErrorProceso == modelos.TipoErrorDatosRevision {
				return DecisionReuso{Accion: AccionReutilizarCompleto}
			}
			// Forzar salta la pausa y el backoff, pero conserva lo que ya respondieron las fuentes.
			return DecisionReuso{Accion: AccionReintentarEtapasFallidas, Motivo: "se pidió forzar el análisis"}
		}
	}
	if opts.Forzar {
		return DecisionReuso{Accion: AccionReanalizarTodo, Motivo: "se pidió forzar el análisis"}
	}
	if c == nil {
		return DecisionReuso{Accion: AccionReanalizarTodo, Motivo: "no tiene evaluación guardada"}
	}
	// Los errores deterministas de datos RUNT requieren revisión manual y nunca entran en bucle.
	if c.TipoErrorProceso == modelos.TipoErrorDatosRevision || c.EstadoProceso == modelos.EstadoIdentidadEnRevision || EsErrorDatosRunt(c) {
		return DecisionReuso{Accion: AccionReutilizarCompleto}
	}
	if modelos.EnPausa(c.EstadoProceso) && c.EvaluacionIdoneidad != nil {
		return DecisionReuso{Accion: AccionReutilizarCompleto}
	}

	maxReintentos := p.MaxReintentos
	if maxReintentos <= 0 {
		maxReintentos = MaxReintentosTecnicos
	}

	if c.EvaluacionIdoneidad == nil {
		if c.ErrorProceso != "" {
			if c.ReintentosTecnicos >= maxReintentos || (c.ProximoReintentoEn != nil && ahora.Before(*c.ProximoReintentoEn)) {
				return DecisionReuso{Accion: AccionOmitirPorBackoff}
			}
			if len(soloDigitos(c.Cedula)) >= 6 {
				return DecisionReuso{Accion: AccionReintentarEtapasFallidas, Motivo: c.ErrorProceso}
			}
		}
		return DecisionReuso{Accion: AccionReanalizarTodo, Motivo: "no tiene evaluación guardada"}
	}

	ev := c.EvaluacionIdoneidad
	if opts.Completo && ev.DescarteTemprano {
		return DecisionReuso{
			Accion: AccionReanalizarTodo,
			Motivo: "se descartó sin consultar todo y ahora se pide el análisis completo",
		}
	}
	if EsDescartadoFirme(c) {
		return DecisionReuso{Accion: AccionReutilizarCompleto}
	}

	if c.ErrorProceso != "" || ev.VerificacionPendiente {
		if c.ReintentosTecnicos >= maxReintentos || (c.ProximoReintentoEn != nil && ahora.Before(*c.ProximoReintentoEn)) {
			return DecisionReuso{Accion: AccionOmitirPorBackoff}
		}
		return DecisionReuso{
			Accion: AccionReintentarEtapasFallidas,
			Motivo: textoOr(c.ErrorProceso, "verificación pendiente"),
		}
	}

	if !ev.DescarteTemprano && len(soloDigitos(c.Cedula)) < 6 {
		return DecisionReuso{Accion: AccionReanalizarTodo, Motivo: "no tiene cédula"}
	}
	return DecisionReuso{Accion: AccionReutilizarCompleto}
}

func dictamenCerrado(c *modelos.Candidato) bool {
	ev := c.EvaluacionIdoneidad
	return ev != nil && !ev.VerificacionPendiente && c.ErrorProceso == "" && !modelos.EnPausa(c.EstadoProceso)
}

// EsErrorDatosRunt indica si el RUNT falló por un error determinista de datos del candidato
// (no recuperable reintentando automáticamente).
func EsErrorDatosRunt(c *modelos.Candidato) bool {
	if c == nil || c.ResultadoRunt == nil {
		return false
	}
	switch c.ResultadoRunt.Estado {
	case "NO_CONSULTADO_SIN_CEDULA", "SIN_APELLIDO", "APELLIDO_NO_COINCIDE":
		return true
	}
	return false
}

// PoliticaFrescuraValidacion controla el TTL por fuente para reutilizar validaciones entre vacantes.
type PoliticaFrescuraValidacion struct {
	Ventanas          map[string]time.Duration
	VentanaPorDefecto time.Duration
}

// NuevaPoliticaFrescuraValidacion devuelve las ventanas estándar (7 días general, 72 horas SIMIT).
func NuevaPoliticaFrescuraValidacion() PoliticaFrescuraValidacion {
	return PoliticaFrescuraValidacion{
		VentanaPorDefecto: 7 * 24 * time.Hour,
		Ventanas: map[string]time.Duration{
			"reintegro":    7 * 24 * time.Hour,
			"adres":        7 * 24 * time.Hour,
			"runt":         7 * 24 * time.Hour,
			"procuraduria": 7 * 24 * time.Hour,
			"ofac":         7 * 24 * time.Hour,
			"sarlaft":      7 * 24 * time.Hour,
			"simit":        72 * time.Hour,
		},
	}
}

// VentanaFuente devuelve el tiempo máximo de vigencia configurado para una fuente.
func (p PoliticaFrescuraValidacion) VentanaFuente(fuente string) time.Duration {
	clave := strings.ToLower(strings.TrimSpace(fuente))
	if p.Ventanas != nil {
		if d, ok := p.Ventanas[clave]; ok {
			return d
		}
	}
	if p.VentanaPorDefecto > 0 {
		return p.VentanaPorDefecto
	}
	return 7 * 24 * time.Hour
}

// EsVigente indica si una validación previa tiene resultado definitivo y está dentro de su ventana temporal.
func (p PoliticaFrescuraValidacion) EsVigente(v modelos.ValidacionVigente, ahora time.Time) bool {
	switch strings.ToLower(strings.TrimSpace(v.Resultado)) {
	case "ok", "rechazado", "alerta":
	default:
		return false
	}
	if strings.TrimSpace(v.DatosJSON) == "" || v.ConsultadoEn.IsZero() {
		return false
	}
	ventana := p.VentanaFuente(v.FuenteCodigo)
	if ventana <= 0 {
		return false
	}
	return ahora.Sub(v.ConsultadoEn) <= ventana
}

// AplicarValidaciones copia sobre c las validaciones vigentes que aún falten (o estén en error) y
// registra OrigenReusoValidaciones para trazabilidad en MySQL antes de guardar.
func (p PoliticaFrescuraValidacion) AplicarValidaciones(c *modelos.Candidato, vigentes []modelos.ValidacionVigente, ahora time.Time) int {
	if c == nil || len(vigentes) == 0 {
		return 0
	}
	reusadas := 0
	for _, v := range vigentes {
		if !p.EsVigente(v, ahora) {
			continue
		}
		fuente := strings.ToLower(strings.TrimSpace(v.FuenteCodigo))
		if resultadoValidoParaReuso(c, fuente) {
			continue
		}
		if !asignarValidacionDesdeJSON(c, fuente, v.DatosJSON) {
			continue
		}
		if v.ValidacionID != "" {
			if c.OrigenReusoValidaciones == nil {
				c.OrigenReusoValidaciones = make(map[string]string)
			}
			c.OrigenReusoValidaciones[fuente] = v.ValidacionID
		}
		reusadas++
	}
	if reusadas > 0 && c.OrigenValidaciones == "" {
		c.OrigenValidaciones = "reuso_cross_vacante"
	}
	return reusadas
}

func asignarValidacionDesdeJSON(c *modelos.Candidato, fuente, datosJSON string) bool {
	switch fuente {
	case "reintegro":
		var r modelos.ResultadoReintegro
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || r.Estado == modelos.ReintegroErrorConsulta {
			return false
		}
		c.ResultadoReintegro = &r
		return true
	case "adres":
		var r modelos.ResultadoAdres
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || adresSinVerificar(&r) {
			return false
		}
		c.ResultadoAdres = &r
		return true
	case "runt":
		var r modelos.ResultadoRunt
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || runtSinVerificar(&r) {
			return false
		}
		c.ResultadoRunt = &r
		return true
	case "simit":
		var r modelos.ResultadoSimit
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || simitSinVerificar(&r) {
			return false
		}
		c.ResultadoSimit = &r
		return true
	case "procuraduria":
		var r modelos.ResultadoProcuraduria
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || strings.HasPrefix(r.Estado, "ERROR") || r.Estado == "NO_APLICA" || r.Estado == "SIN_CEDULA" {
			return false
		}
		c.ResultadoProcuraduria = &r
		return true
	case "ofac":
		var r modelos.ResultadoOfac
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || strings.HasPrefix(r.Estado, "ERROR") || strings.HasPrefix(r.Estado, "NO_CONSULTADO") || r.Estado == "SIN_CEDULA" {
			return false
		}
		c.ResultadoOfac = &r
		return true
	case "sarlaft":
		var r modelos.ResultadoSarlaft
		if err := json.Unmarshal([]byte(datosJSON), &r); err != nil || r.TipoCoincidencia == "LISTA_NO_DISPONIBLE" {
			return false
		}
		c.ResultadoSarlaft = &r
		return true
	}
	return false
}

// resultadoValidoParaReuso indica si el candidato ya cuenta con una respuesta válida (no técnica/error)
// para la etapa dada, permitiendo omitir la consulta externa en reintentos parciales y reuso cross-vacante.
func resultadoValidoParaReuso(c *modelos.Candidato, nombreEtapa string) bool {
	if c == nil {
		return false
	}
	switch nombreEtapa {
	case "reintegro":
		return c.ResultadoReintegro != nil && c.ResultadoReintegro.Estado != modelos.ReintegroErrorConsulta
	case "adres":
		return c.ResultadoAdres != nil && !adresSinVerificar(c.ResultadoAdres)
	case "runt":
		return c.ResultadoRunt != nil && !runtSinVerificar(c.ResultadoRunt)
	case "simit":
		return c.ResultadoSimit != nil && !simitSinVerificar(c.ResultadoSimit)
	case "procuraduria":
		r := c.ResultadoProcuraduria
		return r != nil && !strings.HasPrefix(r.Estado, "ERROR") && r.Estado != "NO_APLICA" && r.Estado != "SIN_CEDULA"
	case "sarlaft":
		r := c.ResultadoSarlaft
		return r != nil && r.TipoCoincidencia != "LISTA_NO_DISPONIBLE"
	case "ofac":
		r := c.ResultadoOfac
		return r != nil && !strings.HasPrefix(r.Estado, "ERROR") && !strings.HasPrefix(r.Estado, "NO_CONSULTADO") && r.Estado != "SIN_CEDULA"
	}
	return false
}
