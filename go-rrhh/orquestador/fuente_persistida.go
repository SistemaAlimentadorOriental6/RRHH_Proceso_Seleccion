package orquestador

import (
	"context"
	"sort"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// fuentePersistida reemplaza a Computrabajo en el reanálisis local: entrega a los candidatos ya guardados
// de la vacante y su perfil (cédula, hoja de vida, texto) tal como quedó en la base o en S3, sin red.
type fuentePersistida struct {
	previos map[string]*modelos.Candidato
}

// ObtenerCandidatosStream recorre lo guardado en el orden original. Devuelve ErrListadoIncompleto: lo
// guardado no prueba quién sigue postulado en el portal, así que nadie se retira de la vacante.
func (f fuentePersistida) ObtenerCandidatosStream(ctx context.Context, _ string, limite int, alDescubrir func(*modelos.Candidato)) error {
	lista := make([]*modelos.Candidato, 0, len(f.previos))
	for _, p := range f.previos {
		if p != nil && p.URLDetalle != "" {
			lista = append(lista, p)
		}
	}
	sort.SliceStable(lista, func(i, j int) bool {
		if lista[i].Indice != lista[j].Indice {
			return lista[i].Indice < lista[j].Indice
		}
		return lista[i].URLDetalle < lista[j].URLDetalle
	})
	for i, p := range lista {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if limite > 0 && i >= limite {
			break
		}
		alDescubrir(&modelos.Candidato{Indice: p.Indice, Nombre: p.Nombre, URLDetalle: p.URLDetalle, URLFoto: p.URLFoto})
	}
	return agentes.ErrListadoIncompleto
}

// ExtraerDetalleCandidato copia el perfil guardado; no consulta el portal.
func (f fuentePersistida) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, carpetaCandidato string) error {
	p := f.previos[c.URLDetalle]
	if p == nil {
		for _, q := range f.previos { // el cf de la URL puede diferir: se busca por postulación
			if q != nil && utilidades.ClaveFicha(q.URLDetalle) == utilidades.ClaveFicha(c.URLDetalle) {
				p = q
				break
			}
		}
	}
	c.CarpetaCandidato = carpetaCandidato
	if p == nil {
		return nil
	}
	c.Cedula, c.IntentosCedula, c.Edad, c.Genero = p.Cedula, p.IntentosCedula, p.Edad, p.Genero
	c.TextoPerfil, c.URLFoto, c.RutaFoto = p.TextoPerfil, p.URLFoto, p.RutaFoto
	c.RutaPDF, c.RutaPerfilPDF, c.RutaCVOriginal, c.URLDescargaCV = p.RutaPDF, p.RutaPerfilPDF, p.RutaCVOriginal, p.URLDescargaCV
	return nil
}
