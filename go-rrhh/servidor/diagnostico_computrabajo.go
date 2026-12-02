package servidor

import (
	"fmt"
	"net/http"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
)

// ResumenCatalogoDiagnostico informa cuántas vacantes activas en MySQL tienen URL navegable de Computrabajo.
type ResumenCatalogoDiagnostico struct {
	TotalActivasPortal int `json:"total_activas_portal"`
	ConURLValida       int `json:"con_url_valida"`
	SinURLValida       int `json:"sin_url_valida"`
}

// DiagnosticoComputrabajoAPI consolida la salud del entorno, las cuentas, el catálogo y la sincronización.
type DiagnosticoComputrabajoAPI struct {
	Entorno             agentes.DiagnosticoEntornoComputrabajo `json:"entorno"`
	Cuentas             []EstadoCuentaPortal                   `json:"cuentas"`
	Catalogo            *ResumenCatalogoDiagnostico            `json:"catalogo,omitempty"`
	Sincronizacion      modelos.EstadoSincronizacion           `json:"sincronizacion"`
	Advertencias        []string                               `json:"advertencias"`
	ListoParaProduccion bool                                   `json:"listo_para_produccion"`
}

// ManejarDiagnosticoComputrabajo sirve GET /api/v2/computrabajo/diagnostico para verificar paridad local/producción.
func (c *ControladorRRHH) ManejarDiagnosticoComputrabajo(w http.ResponseWriter, r *http.Request) {
	entorno := agentes.DiagnosticarEntornoComputrabajo(c.cfg)
	advertencias := append([]string(nil), entorno.Advertencias...)

	cuentas := make([]EstadoCuentaPortal, 0, c.numCuentas)
	for i := 0; i < c.numCuentas && i < len(c.cortacircuitosCT); i++ {
		est := c.estadoCuenta(i)
		cuentas = append(cuentas, est)
		if est.Estado != cuentaActiva {
			advertencias = append(advertencias, fmt.Sprintf("Cuenta %d (%s) en estado %s: %s", est.Cuenta, est.Usuario, est.Estado, est.Motivo))
		}
	}

	var catalogo *ResumenCatalogoDiagnostico
	if c.catalogoDB != nil {
		if vacantes, err := c.catalogoDB.CatalogoVacantes(r.Context(), true, "computrabajo"); err == nil {
			res := &ResumenCatalogoDiagnostico{}
			for _, v := range vacantes {
				if !v.ActivaPortal {
					continue
				}
				res.TotalActivasPortal++
				if urlPortalValida(v.URLCandidatos) {
					res.ConURLValida++
				} else {
					res.SinURLValida++
				}
			}
			catalogo = res
			if res.SinURLValida > 0 {
				advertencias = append(advertencias, fmt.Sprintf("Hay %d vacante(s) activa(s) en MySQL sin URL válida de Computrabajo; ejecute POST /api/v2/computrabajo/sincronizar para actualizarlas", res.SinURLValida))
			}
		} else {
			advertencias = append(advertencias, fmt.Sprintf("No se pudo consultar el catálogo de vacantes en MySQL: %v", err))
		}
	}

	var sinc modelos.EstadoSincronizacion
	if c.servicioSincronizacion != nil {
		sinc = c.servicioSincronizacion.Estado()
	}

	listo := !entorno.SinPantallaGrafica && entorno.EjecutableChrome != ""
	for _, p := range entorno.Perfiles {
		if p.Existe && !p.Escribible {
			listo = false
		}
	}
	if catalogo != nil && catalogo.SinURLValida > 0 {
		listo = false
	}

	w.Header().Set("Cache-Control", "no-store")
	ResponderJSON(w, http.StatusOK, DiagnosticoComputrabajoAPI{
		Entorno:             entorno,
		Cuentas:             cuentas,
		Catalogo:            catalogo,
		Sincronizacion:      sinc,
		Advertencias:        advertencias,
		ListoParaProduccion: listo,
	})
}
