package servidor

import (
	"context"
	"net/http"

	"go-rrhh/almacen"
)

// avancesBase la implementa almacen.Almacen (almacen/avances_areas.go).
type avancesBase interface {
	AvancesDeAreas(ctx context.Context, ids []string) (map[string]almacen.AvanceAreas, error)
}

// miParteLista dice si ese rol ya hizo lo que le toca con la persona; el resultado (sí o no) no importa.
func miParteLista(rol string, p almacen.PersonaValidacion, v almacen.AvanceAreas) bool {
	tiene := func(etapa string) bool {
		estado := p.Etapas[etapa].Estado
		return estado != "" && estado != almacen.EtapaPendiente
	}
	switch rol {
	case almacen.RolFisioterapeuta:
		return tiene("fisioterapeuta")
	case almacen.RolSIES24:
		return v.SIES24
	case almacen.RolSST:
		return v.SST
	case almacen.RolPESV: // las dos pruebas con resultado y con su dictamen guardado
		return tiene("conocimiento") && tiene("tecnica") && v.DictamenesPrueba == 2
	}
	// RRHH: solo cuando terminaron todos los procesos, incluidos SIES24 y SST.
	return p.ProcesoAprobado() && v.SIES24 && v.SST
}

// marcarMiParte llena MiParteLista según el rol de la sesión. Solo sale ese sí o no: ningún rol ve así las
// respuestas de otro.
func (c *ControladorRRHH) marcarMiParte(r *http.Request, lista []almacen.PersonaValidacion) error {
	if c.avances == nil || len(lista) == 0 {
		return nil
	}
	rol := almacen.RolRRHH // sin base de sesiones la API está abierta y se usa la vista de RRHH
	if c.sesiones != nil {
		if u, ok := c.usuarioDe(r); ok {
			rol = u.Rol
		}
	}
	ids := make([]string, len(lista))
	for i, p := range lista {
		ids[i] = p.PostulacionID
	}
	avances, err := c.avances.AvancesDeAreas(r.Context(), ids)
	if err != nil {
		return err
	}
	for i := range lista {
		lista[i].MiParteLista = miParteLista(rol, lista[i], avances[lista[i].PostulacionID])
	}
	return nil
}
