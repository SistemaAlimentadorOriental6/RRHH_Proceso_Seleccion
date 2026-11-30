package servidor

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go-rrhh/almacen"
)

// Las cuentas SIES24 y SST solo ven a las personas que ya completaron y aprobaron todo el proceso de
// entrevista y pruebas (almacen.PersonaValidacion.ProcesoAprobado).
func areaConFiltro(rol string) bool { return rol == almacen.RolSIES24 || rol == almacen.RolSST }

// admisiblesBase lo implementa almacen.Almacen: de un lote de personas, cuáles tienen el SIES24 con admisible = si.
type admisiblesBase interface {
	AdmisiblesSIES24(ctx context.Context, ids []string) (map[string]bool, error)
}

const msgSSTSinSIES24 = "Esta persona se habilita para SST cuando SIES24 la aprueba"

// habilitadaParaRol: SIES24 ve a quien aprobó el proceso; SST, además, a quien SIES24 marcó admisible (admisibles). Otros roles ven todo.
func habilitadaParaRol(rol string, p almacen.PersonaValidacion, admisibles map[string]bool) bool {
	if !areaConFiltro(rol) {
		return true
	}
	return p.ProcesoAprobado() && (rol != almacen.RolSST || admisibles[p.PostulacionID])
}

// admisiblesDe trae en una consulta los admisibles de la lista; solo SST los necesita. Sin base: ninguno.
func (c *ControladorRRHH) admisiblesDe(ctx context.Context, rol string, lista []almacen.PersonaValidacion) (map[string]bool, error) {
	if rol != almacen.RolSST || c.admisibles == nil {
		return nil, nil
	}
	ids := make([]string, 0, len(lista))
	for _, p := range lista {
		if p.ProcesoAprobado() {
			ids = append(ids, p.PostulacionID)
		}
	}
	return c.admisibles.AdmisiblesSIES24(ctx, ids)
}

// filtrarParaRol deja a las personas que ese rol puede ver.
func (c *ControladorRRHH) filtrarParaRol(ctx context.Context, rol string, lista []almacen.PersonaValidacion) ([]almacen.PersonaValidacion, error) {
	adm, err := c.admisiblesDe(ctx, rol, lista)
	if err != nil {
		return nil, err
	}
	salida := make([]almacen.PersonaValidacion, 0, len(lista))
	for _, p := range lista {
		if habilitadaParaRol(rol, p, adm) {
			salida = append(salida, p)
		}
	}
	return salida, nil
}

// restringidaPorEtapas devuelve el rol y true si la petición es de una cuenta SIES24 o SST con sesión.
func (c *ControladorRRHH) restringidaPorEtapas(r *http.Request) (string, bool) {
	if c.sesiones == nil {
		return "", false
	}
	u, ok := c.usuarioDe(r)
	return u.Rol, ok && areaConFiltro(u.Rol)
}

// idPostulacionDeRuta devuelve el id de /api/postulaciones/{id}/...
func idPostulacionDeRuta(ruta string) (string, bool) {
	resto, ok := strings.CutPrefix(ruta, "/api/postulaciones/")
	id, _, _ := strings.Cut(resto, "/")
	return id, ok && id != ""
}

// exigirProcesoAprobado responde 403 (o 503/500) y devuelve false si la persona de la ruta aún no está habilitada para el rol.
func (c *ControladorRRHH) exigirProcesoAprobado(w http.ResponseWriter, r *http.Request, rol string) bool {
	id, ok := idPostulacionDeRuta(r.URL.Path)
	if !ok {
		return true
	}
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return false
	}
	p, err := c.validacion.ValidacionDe(r.Context(), id)
	if err != nil {
		responderErrorValidacion(w, err, "habilitación")
		return false
	}
	if p == nil || !p.ProcesoAprobado() {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Esta persona se habilita cuando completa y aprueba todo el proceso de entrevista y pruebas"})
		return false
	}
	adm, err := c.admisiblesDe(r.Context(), rol, []almacen.PersonaValidacion{*p})
	if err != nil {
		responderErrorValidacion(w, err, "habilitación SST")
		return false
	}
	if !habilitadaParaRol(rol, *p, adm) {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": msgSSTSinSIES24})
		return false
	}
	return true
}

// conteosAprobadas cuenta por día a las personas habilitadas para el rol entre desde y hasta (AAAA-MM-DD), semana por semana.
// shortcut: una lectura completa por semana del rango (hasta unas 53); si pesa, calcularlo en una sola consulta.
func (c *ControladorRRHH) conteosAprobadas(r *http.Request, rol, desde, hasta string) (map[string]int, error) {
	ini, _ := time.Parse("2006-01-02", desde)
	fin, _ := time.Parse("2006-01-02", hasta)
	ini = ini.AddDate(0, 0, -(int(ini.Weekday())+6)%7) // ValidacionSemana lista lunes a domingo: empezar en el lunes de desde
	var todas []almacen.PersonaValidacion
	for dia := ini; !dia.After(fin); dia = dia.AddDate(0, 0, 7) {
		lista, err := c.validacion.ValidacionSemana(r.Context(), dia.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		for _, p := range lista {
			if p.Fecha >= desde && p.Fecha <= hasta {
				todas = append(todas, p)
			}
		}
	}
	visibles, err := c.filtrarParaRol(r.Context(), rol, todas) // una sola consulta de admisibles para todo el rango
	if err != nil {
		return nil, err
	}
	conteos := map[string]int{}
	for _, p := range visibles {
		conteos[p.Fecha]++
	}
	return conteos, nil
}
