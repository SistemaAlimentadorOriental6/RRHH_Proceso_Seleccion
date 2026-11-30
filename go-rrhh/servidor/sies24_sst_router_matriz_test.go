package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
)

const (
	idMatrizAprobadaSi    = "0190f0a2-7c3e-7d4a-9b1e-000000000001"
	idMatrizAprobadaNo    = "0190f0a2-7c3e-7d4a-9b1e-000000000002"
	idMatrizAprobadaLimpia = "0190f0a2-7c3e-7d4a-9b1e-000000000003"
	idMatrizNoAprobada    = "0190f0a2-7c3e-7d4a-9b1e-000000000004"
	idMatrizInexistente   = "0190f0a2-7c3e-7d4a-9b1e-000000000099"
)

// almacenMemoriaMatriz mantiene en memoria sesiones, personas, estudios SIES24 y validaciones SST compartidos.
type almacenMemoriaMatriz struct {
	mu       sync.Mutex
	sesiones map[string]almacen.Usuario
	personas map[string]almacen.PersonaValidacion
	estudios map[string]almacen.EstudioSeguridad
	sst      map[string]almacen.ValidacionSST
}

func nuevoAlmacenMemoriaMatriz() *almacenMemoriaMatriz {
	m := &almacenMemoriaMatriz{
		sesiones: map[string]almacen.Usuario{},
		personas: map[string]almacen.PersonaValidacion{},
		estudios: map[string]almacen.EstudioSeguridad{},
		sst:      map[string]almacen.ValidacionSST{},
	}
	roles := []string{
		almacen.RolRRHH,
		almacen.RolSIES24,
		almacen.RolSST,
		almacen.RolPESV,
		almacen.RolFisioterapeuta,
		almacen.RolCandidato,
	}
	for _, rol := range roles {
		m.sesiones["tok-"+rol] = almacen.Usuario{
			ID:     "0190f0a2-7c3e-7d4a-9b1e-9999999999" + string(rol[0]) + string(rol[1]),
			Correo: rol + "@prueba.local",
			Nombre: "Cuenta " + rol,
			Rol:    rol,
		}
	}
	return m
}

func (m *almacenMemoriaMatriz) IniciarSesion(context.Context, string, string) (almacen.Usuario, string, error) {
	return almacen.Usuario{}, "", almacen.ErrCredenciales
}

func (m *almacenMemoriaMatriz) UsuarioDeSesion(_ context.Context, token string) (almacen.Usuario, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.sesiones[token]
	return u, ok, nil
}

func (m *almacenMemoriaMatriz) CerrarSesion(_ context.Context, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sesiones, token)
	return nil
}

func (m *almacenMemoriaMatriz) ValidacionSemana(_ context.Context, fecha string) ([]almacen.PersonaValidacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var salida []almacen.PersonaValidacion
	for _, p := range m.personas {
		if p.Fecha == fecha {
			salida = append(salida, p)
		}
	}
	return salida, nil
}

func (m *almacenMemoriaMatriz) ValidacionConteos(_ context.Context, desde, hasta string) (map[string]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	conteos := map[string]int{}
	for _, p := range m.personas {
		if p.Fecha >= desde && p.Fecha <= hasta {
			conteos[p.Fecha]++
		}
	}
	return conteos, nil
}

func (m *almacenMemoriaMatriz) ValidacionDe(_ context.Context, postulacionID string) (*almacen.PersonaValidacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.personas[postulacionID]
	if !ok {
		return nil, nil
	}
	copia := p
	return &copia, nil
}

func (m *almacenMemoriaMatriz) ValidacionSeccion(_ context.Context, postulacionID, seccion string) (any, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.personas[postulacionID]; !ok {
		return nil, false, nil
	}
	return map[string]string{"seccion": seccion}, true, nil
}

func (m *almacenMemoriaMatriz) EstudioSeguridadDe(_ context.Context, postulacionID string) (almacen.EstudioSeguridad, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.estudios[postulacionID]; ok {
		return e, nil
	}
	return almacen.EstudioSeguridad{PostulacionID: postulacionID}, nil
}

func (m *almacenMemoriaMatriz) GuardarEstudioSeguridad(_ context.Context, _, postulacionID, admisible, conclusiones string) (almacen.EstudioSeguridad, error) {
	if admisible != "si" && admisible != "no" {
		return almacen.EstudioSeguridad{}, almacen.ErrAdmisibleInvalido
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.personas[postulacionID]; !ok {
		return almacen.EstudioSeguridad{}, almacen.ErrPostulacionNoEncontrada
	}
	if _, ya := m.estudios[postulacionID]; ya {
		return almacen.EstudioSeguridad{}, almacen.ErrYaRegistrado
	}
	if r := []rune(conclusiones); len(r) > 4000 {
		conclusiones = string(r[:4000])
	}
	nuevo := almacen.EstudioSeguridad{
		PostulacionID: postulacionID,
		Admisible:     admisible,
		Conclusiones:  conclusiones,
		ActualizadoEn: time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC),
	}
	m.estudios[postulacionID] = nuevo
	return nuevo, nil
}

func (m *almacenMemoriaMatriz) AdmisiblesSIES24(_ context.Context, ids []string) (map[string]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := map[string]bool{}
	for _, id := range ids {
		if e, ok := m.estudios[id]; ok && e.Admisible == "si" {
			res[id] = true
		}
	}
	return res, nil
}

func (m *almacenMemoriaMatriz) ValidacionSSTDe(_ context.Context, postulacionID string) (almacen.ValidacionSST, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.sst[postulacionID]; ok {
		return v, nil
	}
	return almacen.ValidacionSST{PostulacionID: postulacionID}, nil
}

func (m *almacenMemoriaMatriz) GuardarValidacionSST(_ context.Context, _, postulacionID, aceptado, observaciones, _ string) (almacen.ValidacionSST, error) {
	if aceptado != "si" && aceptado != "no" {
		return almacen.ValidacionSST{}, almacen.ErrAceptadoInvalido
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.personas[postulacionID]; !ok {
		return almacen.ValidacionSST{}, almacen.ErrPostulacionNoEncontrada
	}
	if _, ya := m.sst[postulacionID]; ya {
		return almacen.ValidacionSST{}, almacen.ErrYaRegistrado
	}
	if r := []rune(observaciones); len(r) > 4000 {
		observaciones = string(r[:4000])
	}
	nuevo := almacen.ValidacionSST{
		PostulacionID: postulacionID,
		Aceptado:      aceptado,
		Observaciones: observaciones,
		ActualizadoEn: time.Date(2026, 11, 25, 16, 0, 0, 0, time.UTC),
	}
	m.sst[postulacionID] = nuevo
	return nuevo, nil
}

type entornoRouterMatriz struct {
	handler      http.Handler
	controlador  *ControladorRRHH
	memoria      *almacenMemoriaMatriz
	colaExamenes *colaFalsa
	colaNotif    *colaNotifFalsa
}

func montarEntornoRouterMatriz(t *testing.T) *entornoRouterMatriz {
	t.Helper()
	mem := nuevoAlmacenMemoriaMatriz()
	mem.personas[idMatrizAprobadaSi] = personaAprobada(idMatrizAprobadaSi)
	mem.personas[idMatrizAprobadaNo] = personaAprobada(idMatrizAprobadaNo)
	mem.personas[idMatrizAprobadaLimpia] = personaAprobada(idMatrizAprobadaLimpia)

	incompleta := personaAprobada(idMatrizNoAprobada)
	incompleta.Etapas["conocimiento"] = almacen.EtapaValidacion{Estado: "reprobado"}
	mem.personas[idMatrizNoAprobada] = incompleta

	ce := nuevaCola(time.Now)
	cn := nuevaColaNotif(time.Now)
	ctrl := &ControladorRRHH{
		cfg:              &configuracion.Configuracion{DirectorioDescargas: t.TempDir()},
		base:             context.Background(),
		sesiones:         mem,
		validacion:       mem,
		estudioSeguridad: mem,
		admisibles:       mem,
		validacionSST:    mem,
		colaExamenes:     ce,
		colaNotif:        cn,
	}
	conSoporteSST(ctrl)
	srv := &ServidorWeb{controlador: ctrl}
	return &entornoRouterMatriz{
		handler:      srv.rutas(),
		controlador:  ctrl,
		memoria:      mem,
		colaExamenes: ce,
		colaNotif:    cn,
	}
}

func enviarAlRouter(h http.Handler, metodo, ruta, cookie, cuerpo string) *httptest.ResponseRecorder {
	var lector *strings.Reader
	if cuerpo != "" {
		lector = strings.NewReader(cuerpo)
	} else {
		lector = strings.NewReader("")
	}
	req := httptest.NewRequest(metodo, ruta, lector)
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if metodo == http.MethodPut && strings.HasSuffix(ruta, "/validacion-sst") {
		multi, tipo := cuerpoPeticion(cuerpo)
		req = httptest.NewRequest(metodo, ruta, multi)
		req.Header.Set("Content-Type", tipo)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestMatrizExhaustivaRouterRealRolMetodoRuta recorre todas las combinaciones rol × método × ruta
// (incluidos HEAD, POST, DELETE, PATCH y barra final) pasando por ServidorWeb.rutas() y conSesion.
func TestMatrizExhaustivaRouterRealRolMetodoRuta(t *testing.T) {
	ent := montarEntornoRouterMatriz(t)

	// Pre-cargamos en idMatrizAprobadaSi tanto el estudio SIES24 ('si') como la validación SST ('si')
	// para verificar simultáneamente permisos de lectura, bloqueo de otros roles/métodos y 409 en segundo PUT.
	ent.memoria.estudios[idMatrizAprobadaSi] = almacen.EstudioSeguridad{
		PostulacionID: idMatrizAprobadaSi,
		Admisible:     "si",
		Conclusiones:  "original-sies24",
	}
	ent.memoria.sst[idMatrizAprobadaSi] = almacen.ValidacionSST{
		PostulacionID: idMatrizAprobadaSi,
		Aceptado:      "si",
		Observaciones: "original-sst",
	}

	rutaEstudio := "/api/postulaciones/" + idMatrizAprobadaSi + "/estudio-seguridad"
	rutaEstudioBarra := rutaEstudio + "/"
	rutaSST := "/api/postulaciones/" + idMatrizAprobadaSi + "/validacion-sst"
	rutaSSTBarra := rutaSST + "/"

	rutas := []string{rutaEstudio, rutaEstudioBarra, rutaSST, rutaSSTBarra}
	metodos := []string{
		http.MethodGet,
		http.MethodPut,
		http.MethodHead,
		http.MethodPost,
		http.MethodDelete,
		http.MethodPatch,
	}

	sesiones := []struct {
		nombre string
		cookie string
		rol    string
	}{
		{"sin_sesion", "", ""},
		{"sesion_invalida", "tok-inexistente", ""},
		{"rrhh", "tok-" + almacen.RolRRHH, almacen.RolRRHH},
		{"sies24", "tok-" + almacen.RolSIES24, almacen.RolSIES24},
		{"sst", "tok-" + almacen.RolSST, almacen.RolSST},
		{"pesv", "tok-" + almacen.RolPESV, almacen.RolPESV},
		{"fisioterapeuta", "tok-" + almacen.RolFisioterapeuta, almacen.RolFisioterapeuta},
		{"candidato", "tok-" + almacen.RolCandidato, almacen.RolCandidato},
	}

	codigoEsperado := func(rol, metodo, ruta string) int {
		if rol == "" {
			return http.StatusUnauthorized
		}
		conBarra := strings.HasSuffix(ruta, "/")
		esEstudio := strings.Contains(ruta, "/estudio-seguridad")

		switch rol {
		case almacen.RolCandidato, almacen.RolPESV, almacen.RolFisioterapeuta:
			return http.StatusForbidden
		case almacen.RolSIES24:
			if conBarra || !esEstudio {
				return http.StatusForbidden
			}
			if metodo == http.MethodGet {
				return http.StatusOK
			}
			if metodo == http.MethodPut {
				return http.StatusConflict
			}
			return http.StatusForbidden
		case almacen.RolSST:
			if conBarra || esEstudio {
				return http.StatusForbidden
			}
			if metodo == http.MethodGet {
				return http.StatusOK
			}
			if metodo == http.MethodPut {
				return http.StatusConflict
			}
			return http.StatusForbidden
		case almacen.RolRRHH:
			if conBarra {
				return http.StatusNotFound
			}
			if metodo == http.MethodGet || metodo == http.MethodHead {
				return http.StatusOK
			}
			if metodo == http.MethodPut {
				return http.StatusForbidden
			}
			return http.StatusNotFound
		default:
			return http.StatusForbidden
		}
	}

	for _, ses := range sesiones {
		for _, metodo := range metodos {
			for _, ruta := range rutas {
				cuerpo := ""
				if metodo == http.MethodPut || metodo == http.MethodPost || metodo == http.MethodPatch {
					if strings.Contains(ruta, "estudio-seguridad") {
						cuerpo = `{"admisible":"no","conclusiones":"intento-mutacion"}`
					} else {
						cuerpo = `{"aceptado":"no","observaciones":"intento-mutacion"}`
					}
				}
				rec := enviarAlRouter(ent.handler, metodo, ruta, ses.cookie, cuerpo)
				esperado := codigoEsperado(ses.rol, metodo, ruta)
				if rec.Code != esperado {
					t.Errorf("sesión=%s método=%s ruta=%s: obtuvo %d (%s), esperaba %d",
						ses.nombre, metodo, ruta, rec.Code, strings.TrimSpace(rec.Body.String()), esperado)
				}
			}
		}
	}

	// Ninguna de las 192 peticiones pudo haber alterado los valores registrados originalmente.
	est := ent.memoria.estudios[idMatrizAprobadaSi]
	if est.Admisible != "si" || est.Conclusiones != "original-sies24" {
		t.Fatalf("el estudio de seguridad fue alterado tras la matriz: %+v", est)
	}
	val := ent.memoria.sst[idMatrizAprobadaSi]
	if val.Aceptado != "si" || val.Observaciones != "original-sst" {
		t.Fatalf("la validación SST fue alterada tras la matriz: %+v", val)
	}
}

// TestFlujoCompletoRouterRealEscrituraUnicaYHabilitacionSST verifica de principio a fin:
// 1) bloqueo previo de SST sin estudio SIES24; 2) validaciones 400 sin consumir turno;
// 3) registro único SIES24 'si' que habilita SST; 4) registro único SST; 5) bloqueo permanente con SIES24 'no'.
func TestFlujoCompletoRouterRealEscrituraUnicaYHabilitacionSST(t *testing.T) {
	ent := montarEntornoRouterMatriz(t)
	tokSIES := "tok-" + almacen.RolSIES24
	tokSST := "tok-" + almacen.RolSST
	tokRRHH := "tok-" + almacen.RolRRHH

	rutaEstSi := "/api/postulaciones/" + idMatrizAprobadaLimpia + "/estudio-seguridad"
	rutaSSTSi := "/api/postulaciones/" + idMatrizAprobadaLimpia + "/validacion-sst"
	rutaValSi := "/api/postulaciones/" + idMatrizAprobadaLimpia + "/validacion"

	// 1. Antes del estudio SIES24, SST no puede ver ni escribir sobre una persona aprobada.
	for _, m := range []string{http.MethodGet, http.MethodPut} {
		rec := enviarAlRouter(ent.handler, m, rutaSSTSi, tokSST, `{"aceptado":"si","observaciones":"adelantado"}`)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), msgSSTSinSIES24) {
			t.Fatalf("SST %s antes de SIES24: código=%d cuerpo=%s", m, rec.Code, rec.Body.String())
		}
	}
	if rec := enviarAlRouter(ent.handler, http.MethodGet, rutaValSi, tokSST, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("SST GET /validacion antes de SIES24 debía dar 403, dio %d", rec.Code)
	}
	if _, existe := ent.memoria.sst[idMatrizAprobadaLimpia]; existe || len(ent.colaNotif.filas) != 0 {
		t.Fatal("SST bloqueado no debe guardar ni encolar notificaciones")
	}

	// 2. Entradas inválidas de SIES24 devuelven 400 y NO gastan la única escritura.
	for _, invalido := range []string{`{mal`, `{"admisible":""}`, `{"admisible":"SI"}`, `{"admisible":"quizas"}`} {
		if rec := enviarAlRouter(ent.handler, http.MethodPut, rutaEstSi, tokSIES, invalido); rec.Code != http.StatusBadRequest {
			t.Fatalf("cuerpo %q debía dar 400, dio %d", invalido, rec.Code)
		}
	}
	if _, existe := ent.memoria.estudios[idMatrizAprobadaLimpia]; existe {
		t.Fatal("peticiones 400 no deben registrar el estudio")
	}

	// 3. Otros roles tampoco pueden registrar el estudio en una postulación virgen.
	for _, rol := range []string{almacen.RolRRHH, almacen.RolSST, almacen.RolPESV, almacen.RolFisioterapeuta, almacen.RolCandidato} {
		rec := enviarAlRouter(ent.handler, http.MethodPut, rutaEstSi, "tok-"+rol, `{"admisible":"si","conclusiones":"x"}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("rol %s en PUT virgen estudio-seguridad debía dar 403, dio %d", rol, rec.Code)
		}
	}

	// 4. SIES24 registra 'si' por primera vez -> 200 y encola exámenes médicos.
	rec := enviarAlRouter(ent.handler, http.MethodPut, rutaEstSi, tokSIES, `{"admisible":"si","conclusiones":"Verificado OK"}`)
	if rec.Code != http.StatusOK || ent.colaExamenes.estado(idMatrizAprobadaLimpia).Estado != "pendiente" {
		t.Fatalf("primer PUT SIES24: código=%d cola=%+v", rec.Code, ent.colaExamenes.estado(idMatrizAprobadaLimpia))
	}

	// Segundo PUT de SIES24 (incluso con el mismo 'si' o intentando pasar a 'no') -> 409 y dato intacto.
	for _, intento := range []string{`{"admisible":"no","conclusiones":"revocar"}`, `{"admisible":"si","conclusiones":"otra nota"}`} {
		rec2 := enviarAlRouter(ent.handler, http.MethodPut, rutaEstSi, tokSIES, intento)
		if rec2.Code != http.StatusConflict || !strings.Contains(rec2.Body.String(), msgYaRegistrado) {
			t.Fatalf("segundo PUT SIES24 (%s): código=%d cuerpo=%s", intento, rec2.Code, rec2.Body.String())
		}
	}
	if got := ent.memoria.estudios[idMatrizAprobadaLimpia]; got.Admisible != "si" || got.Conclusiones != "Verificado OK" {
		t.Fatalf("el estudio cambió tras el 409: %+v", got)
	}

	// 5. Ahora SST queda habilitado para esa persona en listado semanal, conteos, detalle y validacion-sst.
	recSem := enviarAlRouter(ent.handler, http.MethodGet, "/api/validacion-personal/semanas/2026-11-16", tokSST, "")
	if recSem.Code != http.StatusOK || !strings.Contains(recSem.Body.String(), idMatrizAprobadaLimpia) {
		t.Fatalf("SST semana debía incluir %s: %d %s", idMatrizAprobadaLimpia, recSem.Code, recSem.Body.String())
	}
	recCont := enviarAlRouter(ent.handler, http.MethodGet, "/api/validacion-personal/conteos?desde=2026-11-16&hasta=2026-11-22", tokSST, "")
	var mapaConteos map[string]int
	if err := json.Unmarshal(recCont.Body.Bytes(), &mapaConteos); err != nil || mapaConteos["2026-11-16"] != 1 {
		t.Fatalf("conteos SST inesperados: %d %s", recCont.Code, recCont.Body.String())
	}
	if recVal := enviarAlRouter(ent.handler, http.MethodGet, rutaValSi, tokSST, ""); recVal.Code != http.StatusOK {
		t.Fatalf("SST GET /validacion tras SIES24 'si': %d %s", recVal.Code, recVal.Body.String())
	}

	// Entradas inválidas de SST -> 400 sin gastar el turno.
	for _, invalido := range []string{`{mal`, `{"aceptado":""}`, `{"aceptado":"NO"}`, `{"aceptado":"1"}`} {
		if recInv := enviarAlRouter(ent.handler, http.MethodPut, rutaSSTSi, tokSST, invalido); recInv.Code != http.StatusBadRequest {
			t.Fatalf("SST cuerpo inválido %q debía dar 400, dio %d", invalido, recInv.Code)
		}
	}

	// Otros roles no pueden registrar validación SST en postulación habilitada y virgen.
	for _, rol := range []string{almacen.RolRRHH, almacen.RolSIES24, almacen.RolPESV, almacen.RolFisioterapeuta, almacen.RolCandidato} {
		recRol := enviarAlRouter(ent.handler, http.MethodPut, rutaSSTSi, "tok-"+rol, `{"aceptado":"si","observaciones":"x"}`)
		if recRol.Code != http.StatusForbidden {
			t.Fatalf("rol %s en PUT virgen validacion-sst debía dar 403, dio %d", rol, recRol.Code)
		}
	}

	// SST registra 'si' una sola vez -> 200 y encola documentos.
	recSST := enviarAlRouter(ent.handler, http.MethodPut, rutaSSTSi, tokSST, `{"aceptado":"si","observaciones":"Exámenes aptos"}`)
	if recSST.Code != http.StatusOK || ent.colaNotif.estado(idMatrizAprobadaLimpia, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatalf("primer PUT SST: código=%d cola=%+v", recSST.Code, ent.colaNotif.filas)
	}

	// Segundo PUT de SST -> 409, conserva 'si' y NO cancela la notificación encolada.
	recSST2 := enviarAlRouter(ent.handler, http.MethodPut, rutaSSTSi, tokSST, `{"aceptado":"no","observaciones":"intento cambio"}`)
	if recSST2.Code != http.StatusConflict || !strings.Contains(recSST2.Body.String(), msgYaRegistrado) {
		t.Fatalf("segundo PUT SST: %d %s", recSST2.Code, recSST2.Body.String())
	}
	if got := ent.memoria.sst[idMatrizAprobadaLimpia]; got.Aceptado != "si" || got.Observaciones != "Exámenes aptos" {
		t.Fatalf("validación SST alterada tras 409: %+v", got)
	}
	if ent.colaNotif.estado(idMatrizAprobadaLimpia, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatal("el 409 en SST no debe cancelar ni alterar la cola de notificaciones")
	}

	// RRHH lee ambos resultados íntegros pero no puede sobrescribir ninguno.
	if r1 := enviarAlRouter(ent.handler, http.MethodGet, rutaEstSi, tokRRHH, ""); r1.Code != http.StatusOK || !strings.Contains(r1.Body.String(), `"Verificado OK"`) {
		t.Fatalf("RRHH GET estudio-seguridad: %d %s", r1.Code, r1.Body.String())
	}
	if r2 := enviarAlRouter(ent.handler, http.MethodGet, rutaSSTSi, tokRRHH, ""); r2.Code != http.StatusOK || !strings.Contains(r2.Body.String(), `"Exámenes aptos"`) {
		t.Fatalf("RRHH GET validacion-sst: %d %s", r2.Code, r2.Body.String())
	}

	// 6. En otra persona aprobada donde SIES24 registra 'no': no se puede cambiar a 'si' y SST jamás accede.
	rutaEstNo := "/api/postulaciones/" + idMatrizAprobadaNo + "/estudio-seguridad"
	rutaSSTNo := "/api/postulaciones/" + idMatrizAprobadaNo + "/validacion-sst"
	if rNo := enviarAlRouter(ent.handler, http.MethodPut, rutaEstNo, tokSIES, `{"admisible":"no","conclusiones":"No admisible"}`); rNo.Code != http.StatusOK {
		t.Fatalf("PUT SIES24 'no': %d %s", rNo.Code, rNo.Body.String())
	}
	if ent.colaExamenes.estado(idMatrizAprobadaNo).Estado != "sin_cola" {
		t.Fatal("estudio 'no' no debe encolar exámenes médicos")
	}
	if rCambio := enviarAlRouter(ent.handler, http.MethodPut, rutaEstNo, tokSIES, `{"admisible":"si","conclusiones":"corregir"}`); rCambio.Code != http.StatusConflict {
		t.Fatalf("SIES24 no debe poder cambiar 'no' a 'si': %d", rCambio.Code)
	}
	for _, m := range []string{http.MethodGet, http.MethodPut} {
		if rBloq := enviarAlRouter(ent.handler, m, rutaSSTNo, tokSST, `{"aceptado":"si"}`); rBloq.Code != http.StatusForbidden {
			t.Fatalf("SST %s con estudio 'no' debía dar 403, dio %d", m, rBloq.Code)
		}
	}
}

// TestRestriccionesProcesoNoAprobadoYLogoutRouterReal comprueba que ni SIES24 ni SST acceden a personas
// con proceso incompleto o inexistentes (incluso si tienen estudio 'si' previo), y que logout invalida al instante.
func TestRestriccionesProcesoNoAprobadoYLogoutRouterReal(t *testing.T) {
	ent := montarEntornoRouterMatriz(t)
	// Aunque tuviera estudio 'si' en base, su proceso tiene una etapa reprobada: SST y SIES24 deben recibir 403.
	ent.memoria.estudios[idMatrizNoAprobada] = almacen.EstudioSeguridad{PostulacionID: idMatrizNoAprobada, Admisible: "si"}

	for _, id := range []string{idMatrizNoAprobada, idMatrizInexistente} {
		for _, m := range []string{http.MethodGet, http.MethodPut} {
			rSIES := enviarAlRouter(ent.handler, m, "/api/postulaciones/"+id+"/estudio-seguridad", "tok-"+almacen.RolSIES24, `{"admisible":"si"}`)
			if rSIES.Code != http.StatusForbidden || !strings.Contains(rSIES.Body.String(), "completa y aprueba todo el proceso") {
				t.Errorf("SIES24 %s id=%s: código=%d cuerpo=%s", m, id, rSIES.Code, rSIES.Body.String())
			}
			rSST := enviarAlRouter(ent.handler, m, "/api/postulaciones/"+id+"/validacion-sst", "tok-"+almacen.RolSST, `{"aceptado":"si"}`)
			if rSST.Code != http.StatusForbidden || !strings.Contains(rSST.Body.String(), "completa y aprueba todo el proceso") {
				t.Errorf("SST %s id=%s: código=%d cuerpo=%s", m, id, rSST.Code, rSST.Body.String())
			}
		}
	}

	// Calentamos la caché sesionesVistas y cerramos sesión por el router: la cookie debe responder 401 de inmediato.
	ruta := "/api/postulaciones/" + idMatrizAprobadaLimpia + "/estudio-seguridad"
	if r := enviarAlRouter(ent.handler, http.MethodGet, ruta, "tok-"+almacen.RolSIES24, ""); r.Code != http.StatusOK {
		t.Fatalf("GET previo al logout: %d", r.Code)
	}
	if r := enviarAlRouter(ent.handler, http.MethodPost, "/api/auth/logout", "tok-"+almacen.RolSIES24, ""); r.Code != http.StatusOK {
		t.Fatalf("logout: %d", r.Code)
	}
	for _, m := range []string{http.MethodGet, http.MethodPut} {
		if r := enviarAlRouter(ent.handler, m, ruta, "tok-"+almacen.RolSIES24, `{"admisible":"si"}`); r.Code != http.StatusUnauthorized {
			t.Fatalf("tras logout %s debía dar 401, dio %d", m, r.Code)
		}
	}
}
