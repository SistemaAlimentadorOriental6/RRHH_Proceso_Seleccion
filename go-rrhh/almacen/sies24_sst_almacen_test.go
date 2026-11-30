package almacen

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

type filaResultadoUnicoStub struct {
	decision string
	texto    string
	fecha    time.Time
}

func montarAlmacenResultadosUnicosStub(t *testing.T, postulacionesExistentes map[string]bool) (*Almacen, map[string]filaResultadoUnicoStub, map[string]filaResultadoUnicoStub) {
	t.Helper()
	var mu sync.Mutex
	estudios := map[string]filaResultadoUnicoStub{}
	validacionesSST := map[string]filaResultadoUnicoStub{}

	claveBinaria := func(v driver.Value) string {
		b, ok := v.([]byte)
		if !ok {
			return ""
		}
		u, err := uuid.FromBytes(b)
		if err != nil {
			return ""
		}
		return u.String()
	}

	onQuery := func(q string, args []driver.NamedValue) (consultaStub, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(q, "FROM estudios_seguridad WHERE postulacion_id = ?"):
			id := claveBinaria(args[0].Value)
			f, ok := estudios[id]
			if !ok {
				return consultaStub{cols: []string{"admisible", "conclusiones", "actualizado_en"}}, nil
			}
			return consultaStub{
				cols: []string{"admisible", "conclusiones", "actualizado_en"},
				rows: [][]driver.Value{{f.decision, f.texto, f.fecha}},
			}, nil
		case strings.Contains(q, "FROM validaciones_sst WHERE postulacion_id = ?"):
			id := claveBinaria(args[0].Value)
			f, ok := validacionesSST[id]
			if !ok {
				return consultaStub{cols: []string{"aceptado", "observaciones", "actualizado_en", "clave_almacen"}}, nil
			}
			return consultaStub{
				cols: []string{"aceptado", "observaciones", "actualizado_en", "clave_almacen"},
				rows: [][]driver.Value{{f.decision, f.texto, f.fecha, ""}},
			}, nil
		case strings.Contains(q, "FROM estudios_seguridad WHERE admisible = 'si'"):
			var filas [][]driver.Value
			for _, arg := range args {
				id := claveBinaria(arg.Value)
				if f, ok := estudios[id]; ok && f.decision == "si" {
					filas = append(filas, []driver.Value{arg.Value})
				}
			}
			return consultaStub{cols: []string{"postulacion_id"}, rows: filas}, nil
		default:
			return consultaStub{}, nil
		}
	}

	onExec := func(q string, args []driver.NamedValue) (int64, int64, error) {
		mu.Lock()
		defer mu.Unlock()
		id := claveBinaria(args[0].Value)
		if !postulacionesExistentes[id] {
			return 0, 0, &mysql.MySQLError{Number: 1452, Message: "clave foránea inexistente"}
		}
		decision, _ := args[1].Value.(string)
		texto, _ := args[2].Value.(string)
		fecha, _ := args[4].Value.(time.Time)

		switch {
		case strings.Contains(q, "INSERT INTO estudios_seguridad"):
			if _, dup := estudios[id]; dup {
				return 0, 0, &mysql.MySQLError{Number: 1062, Message: "entrada duplicada"}
			}
			estudios[id] = filaResultadoUnicoStub{decision: decision, texto: texto, fecha: fecha}
			return 0, 1, nil
		case strings.Contains(q, "INSERT INTO validaciones_sst"):
			if _, dup := validacionesSST[id]; dup {
				return 0, 0, &mysql.MySQLError{Number: 1062, Message: "entrada duplicada"}
			}
			validacionesSST[id] = filaResultadoUnicoStub{decision: decision, texto: texto, fecha: fecha}
			return 0, 1, nil
		default:
			return 0, 0, errors.New("sentencia inesperada: " + q)
		}
	}

	a, _ := nuevoAlmacenStub(t, onQuery, onExec)
	return a, estudios, validacionesSST
}

func TestAlmacenEstudioSeguridadEscrituraUnicaYValidaciones(t *testing.T) {
	ctx := context.Background()
	usuarioID := uuid.NewString()
	postSi := uuid.NewString()
	postNo := uuid.NewString()
	postFaltante := uuid.NewString()

	a, estudios, _ := montarAlmacenResultadosUnicosStub(t, map[string]bool{postSi: true, postNo: true})

	// Sin registro previo devuelve estructura vacía sin error; UUID inválido devuelve ErrPostulacionNoEncontrada.
	vacio, err := a.EstudioSeguridadDe(ctx, postSi)
	if err != nil || vacio.Admisible != "" || vacio.Conclusiones != "" || vacio.PostulacionID != postSi {
		t.Fatalf("lectura vacía inesperada: %+v, err=%v", vacio, err)
	}
	if _, err := a.EstudioSeguridadDe(ctx, "no-es-uuid"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("UUID inválido en lectura debía dar ErrPostulacionNoEncontrada, dio %v", err)
	}

	// Valores fuera de 'si'|'no' fallan con ErrAdmisibleInvalido sin tocar la tabla.
	for _, malo := range []string{"", "SI", "No", "true", "1"} {
		if _, err := a.GuardarEstudioSeguridad(ctx, usuarioID, postSi, malo, "x"); !errors.Is(err, ErrAdmisibleInvalido) {
			t.Fatalf("admisible=%q: err=%v, esperaba ErrAdmisibleInvalido", malo, err)
		}
	}
	if _, err := a.GuardarEstudioSeguridad(ctx, usuarioID, "no-es-uuid", "si", "x"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("UUID inválido en escritura: %v", err)
	}
	if _, err := a.GuardarEstudioSeguridad(ctx, usuarioID, postFaltante, "si", "x"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("postulación inexistente (1452): %v", err)
	}

	// Primer guardado recorta a 4000 runas UTF-8 sin romper caracteres multibyte y persiste.
	textoLargo := strings.Repeat("áéíóúñ", 700) // 4200 runas
	guardado, err := a.GuardarEstudioSeguridad(ctx, usuarioID, postSi, "si", textoLargo)
	if err != nil || guardado.Admisible != "si" || utf8.RuneCountInString(guardado.Conclusiones) != 4000 || !utf8.ValidString(guardado.Conclusiones) {
		t.Fatalf("primer guardado inesperado: err=%v admisible=%q runas=%d", err, guardado.Admisible, utf8.RuneCountInString(guardado.Conclusiones))
	}

	// Segundo guardado sobre la misma postulación devuelve ErrYaRegistrado y no altera el dato.
	if _, err := a.GuardarEstudioSeguridad(ctx, usuarioID, postSi, "no", "intento cambio"); !errors.Is(err, ErrYaRegistrado) {
		t.Fatalf("segundo guardado debía dar ErrYaRegistrado, dio %v", err)
	}
	if estudios[postSi].decision != "si" || utf8.RuneCountInString(estudios[postSi].texto) != 4000 {
		t.Fatalf("el registro original se alteró: %+v", estudios[postSi])
	}

	// AdmisiblesSIES24 solo incluye las que tienen admisible = 'si', excluyendo 'no' y las sin estudio.
	if _, err := a.GuardarEstudioSeguridad(ctx, usuarioID, postNo, "no", "rechazado"); err != nil {
		t.Fatalf("guardado 'no' en otra postulación: %v", err)
	}
	adm, err := a.AdmisiblesSIES24(ctx, []string{postSi, postNo, postFaltante, "id-invalido"})
	if err != nil || !adm[postSi] || adm[postNo] || adm[postFaltante] || len(adm) != 1 {
		t.Fatalf("AdmisiblesSIES24 = %v, err=%v", adm, err)
	}
}

func TestAlmacenValidacionSSTEscrituraUnicaYValidaciones(t *testing.T) {
	ctx := context.Background()
	usuarioID := uuid.NewString()
	postID := uuid.NewString()
	postFaltante := uuid.NewString()

	a, _, validacionesSST := montarAlmacenResultadosUnicosStub(t, map[string]bool{postID: true})

	vacio, err := a.ValidacionSSTDe(ctx, postID)
	if err != nil || vacio.Aceptado != "" || vacio.Observaciones != "" || vacio.PostulacionID != postID {
		t.Fatalf("lectura vacía SST inesperada: %+v, err=%v", vacio, err)
	}
	if _, err := a.ValidacionSSTDe(ctx, "no-es-uuid"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("UUID inválido en ValidacionSSTDe: %v", err)
	}

	for _, malo := range []string{"", "SI", "NO", "apto"} {
		if _, err := a.GuardarValidacionSST(ctx, usuarioID, postID, malo, "obs", "123/validacion-sst/x.pdf"); !errors.Is(err, ErrAceptadoInvalido) {
			t.Fatalf("aceptado=%q: err=%v, esperaba ErrAceptadoInvalido", malo, err)
		}
	}
	if _, err := a.GuardarValidacionSST(ctx, usuarioID, "no-es-uuid", "si", "obs", "123/validacion-sst/x.pdf"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("UUID inválido en GuardarValidacionSST: %v", err)
	}
	if _, err := a.GuardarValidacionSST(ctx, usuarioID, postFaltante, "si", "obs", "123/validacion-sst/x.pdf"); !errors.Is(err, ErrPostulacionNoEncontrada) {
		t.Fatalf("postulación inexistente (1452) en SST: %v", err)
	}

	obsLarga := strings.Repeat("ñ", 4100)
	guardado, err := a.GuardarValidacionSST(ctx, usuarioID, postID, "no", obsLarga, "123/validacion-sst/x.pdf")
	if err != nil || guardado.Aceptado != "no" || utf8.RuneCountInString(guardado.Observaciones) != 4000 {
		t.Fatalf("primer guardado SST inesperado: err=%v aceptado=%q runas=%d", err, guardado.Aceptado, utf8.RuneCountInString(guardado.Observaciones))
	}

	if _, err := a.GuardarValidacionSST(ctx, usuarioID, postID, "si", "cambiar a si", "123/validacion-sst/x.pdf"); !errors.Is(err, ErrYaRegistrado) {
		t.Fatalf("segundo guardado SST debía dar ErrYaRegistrado, dio %v", err)
	}
	if validacionesSST[postID].decision != "no" || utf8.RuneCountInString(validacionesSST[postID].texto) != 4000 {
		t.Fatalf("la validación SST original se alteró: %+v", validacionesSST[postID])
	}
}

func TestAdmisiblesSIES24TablaAusenteDegradaAVacio(t *testing.T) {
	a, _ := nuevoAlmacenStub(t, func(string, []driver.NamedValue) (consultaStub, error) {
		return consultaStub{}, &mysql.MySQLError{Number: 1146, Message: "Table estudios_seguridad doesn't exist"}
	}, nil)
	got, err := a.AdmisiblesSIES24(context.Background(), []string{uuid.NewString()})
	if err != nil || len(got) != 0 {
		t.Fatalf("con tabla ausente (1146) SST no debe ver a nadie ni fallar: got=%v err=%v", got, err)
	}
}
