package orquestador

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// EscritorCandidato persiste el estado consolidado de un candidato en base de datos.
type EscritorCandidato interface {
	GuardarCandidato(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) error
}

// LectorPreviosVacante recupera los candidatos ya evaluados de una vacante.
type LectorPreviosVacante interface {
	CandidatosPrevios(ctx context.Context, oferta modelos.OfertaLaboral) (map[string]*modelos.Candidato, error)
}

// GestorVigenciaVacante actualiza vigencia y retiros en la vacante.
type GestorVigenciaVacante interface {
	MarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urls, retirados []string) error
}

// GestorAusenciasVacante persiste ausencias consecutivas y reactiva postulaciones vistas.
type GestorAusenciasVacante interface {
	ConfirmarAusenciasYMarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urlsVistas []string) ([]string, error)
}

// ProveedorValidacionesPersona consulta validaciones previas vigentes de la misma persona en otras vacantes.
type ProveedorValidacionesPersona interface {
	ValidacionesVigentesDePersona(ctx context.Context, cedula, excluirOfertaID string) ([]modelos.ValidacionVigente, error)
}

// RegistradorReintentosTecnicos actualiza el backoff o marca revisión manual en postulaciones existentes.
type RegistradorReintentosTecnicos interface {
	RegistrarReintentoTecnico(ctx context.Context, postulacionID, tipoError, mensaje string, ahora time.Time) error
}

// RegistradorFichasPostulacion asocia URLs/fichas adicionales a una postulación existente.
type RegistradorFichasPostulacion interface {
	RegistrarFichaPostulacion(ctx context.Context, postulacionID, ofertaID, urlDetalle, origen string) error
}

// ControlCedula decide quién puede consultar las fuentes por una cédula: solo la primera postulación
// y solo mientras no tenga dictamen.
type ControlCedula interface {
	// ReservarCedula devuelve nil si c puede validar; la reserva es atómica entre análisis simultáneos.
	ReservarCedula(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) (*modelos.Omision, error)
	// LiberarCedula deshace la reserva de una cédula que resultó no ser de esa persona.
	LiberarCedula(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) error
}

// Persistencia es el contrato compuesto de base de datos para análisis completos (implementado por almacen.Almacen).
type Persistencia interface {
	EscritorCandidato
	LectorPreviosVacante
	GestorVigenciaVacante
	// Parte obligatoria: un envoltorio sin el control dejaría revalidar sin avisar.
	ControlCedula
}

const plazoPersistencia = 30 * time.Second

// ausentes recuerda en memoria, por vacante, quién faltó cuando la persistencia no implementa GestorAusenciasVacante.
var (
	muAusentes sync.Mutex
	ausentes   = map[string]map[string]bool{}
)

// ausentesConfirmados devuelve las fichas de previos que faltan en vistos y ya faltaban la vez anterior.
func ausentesConfirmados(idOferta string, previos map[string]*modelos.Candidato, vistos map[string]bool) []string {
	muAusentes.Lock()
	defer muAusentes.Unlock()
	antes := ausentes[idOferta]
	ahora := map[string]bool{}
	var confirmados []string
	for u := range previos {
		if vistos[u] {
			continue
		}
		ahora[u] = true
		if antes[u] {
			confirmados = append(confirmados, u)
		}
	}
	ausentes[idOferta] = ahora
	return confirmados
}

// confirmarVigenciaVacante actualiza vigencia y ausencias solo si el listado fue completo; usa
// ConfirmarAusenciasYMarcarVigentes cuando está disponible para persistir ausencias entre reinicios.
func confirmarVigenciaVacante(
	ctx context.Context,
	p Persistencia,
	gestor GestorAusenciasVacante,
	oferta modelos.OfertaLaboral,
	orden []string,
	previos map[string]*modelos.Candidato,
	vistos map[string]bool,
	incompleto bool,
) error {
	if incompleto {
		return nil
	}
	if gestor == nil && p != nil {
		if g, ok := p.(GestorAusenciasVacante); ok {
			gestor = g
		}
	}
	if gestor != nil {
		_, err := gestor.ConfirmarAusenciasYMarcarVigentes(ctx, oferta, orden)
		return err
	}
	if p != nil {
		retirados := ausentesConfirmados(oferta.ID, previos, vistos)
		return p.MarcarVigentes(ctx, oferta, orden, retirados)
	}
	return nil
}

// guardarEnBase guarda al candidato sin heredar la cancelación del análisis: un candidato que ya
// terminó se conserva aunque el usuario cancele el job justo después.
func guardarEnBase(p EscritorCandidato, oferta modelos.OfertaLaboral, c *modelos.Candidato) error {
	if p == nil {
		return nil
	}
	// El contacto se lee antes de guardar: GuardarCandidato puede subir los archivos a S3 y borrar la copia
	// local, y leerlos después los volvería a bajar.
	g, conContacto := p.(GuardadorContactoCV)
	var ct utilidades.ContactoCV
	if conContacto {
		ct = contactoPropio(c, c.Cedula, false)
	}
	ctx, cancel := context.WithTimeout(context.Background(), plazoPersistencia)
	defer cancel()
	if err := p.GuardarCandidato(ctx, oferta, c); err != nil {
		return err
	}
	if conContacto && c.PostulacionID != "" && (ct.Correo != "" || ct.Telefono != "") {
		// Sin esto el flujo normal no dejaba contacto y la citación no tenía a qué celular escribir.
		// Un fallo aquí no deshace el guardado del candidato.
		if err := g.GuardarContactoCV(ctx, c.PostulacionID, ct.Correo, ct.Telefono); err != nil {
			fmt.Printf("[!] No se pudo guardar el contacto de la hoja de vida: %v\n", err)
		}
	}
	return nil
}

// GuardadorContactoCV guarda el correo y el celular de la hoja de vida sin pisar los que ya había.
type GuardadorContactoCV interface {
	GuardarContactoCV(ctx context.Context, postulacionID, correo, celular string) error
}
