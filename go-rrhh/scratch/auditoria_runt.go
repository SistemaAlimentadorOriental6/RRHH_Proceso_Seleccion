//go:build ignore

// Mide el ciclo captcha→OCR→/auth del RUNT: cuánto tarda cada paso y qué fracción de intentos acierta.
// Uso desde go-rrhh: go run scratch/auditoria_runt.go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/ocr"
)

func main() {
	cfg, _ := configuracion.Cargar()
	base := strings.TrimRight(cfg.URLRuntAPI, "/")
	cli := &http.Client{Timeout: 18 * time.Second}
	t0 := time.Now()
	sol := ocr.NuevoSolucionador("")
	fmt.Printf("arranque/verificación del solucionador OCR: %.2fs (ruta %q)\n", time.Since(t0).Seconds(), sol.RutaSolver)
	pedir := func(m, ruta string, cuerpo []byte) (*http.Response, error) {
		var r io.Reader
		if cuerpo != nil {
			r = bytes.NewReader(cuerpo)
		}
		req, _ := http.NewRequest(m, base+ruta, r)
		req.Header.Set("Origin", "https://portalpublico.runt.gov.co")
		req.Header.Set("Referer", "https://portalpublico.runt.gov.co/")
		if cuerpo != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return cli.Do(req)
	}
	var gen, oc, au, tot []float64
	resultados := map[string]int{}
	const n = 20
	for i := 1; i <= n; i++ {
		ini := time.Now()
		t := time.Now()
		resp, err := pedir("GET", "/captcha/libre-captcha/generar", nil)
		if err != nil {
			resultados["error red captcha"]++
			continue
		}
		var cap struct{ ID, Imagen string }
		_ = json.NewDecoder(resp.Body).Decode(&cap)
		resp.Body.Close()
		gen = append(gen, time.Since(t).Seconds())
		t = time.Now()
		txt, err := sol.Resolver(cap.Imagen)
		oc = append(oc, time.Since(t).Seconds())
		if err != nil || len(txt) != 5 {
			resultados["OCR no leyó 5 caracteres"]++
			tot = append(tot, time.Since(ini).Seconds())
			continue
		}
		t = time.Now()
		cuerpo, _ := json.Marshal(map[string]any{"tipoConsulta": "1", "tipoDocumento": "C", "documento": "1234567899", "noDocumento": "1234567899",
			"primerApellido": "GOMEZ", "primerApelido": "GOMEZ", "captcha": txt, "idLibreCaptcha": cap.ID, "valueCaptchaEncripted": "", "reCaptcha": nil})
		resp, err = pedir("POST", "/auth", cuerpo)
		if err != nil {
			resultados["error red /auth"]++
			continue
		}
		var d map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&d)
		resp.Body.Close()
		au = append(au, time.Since(t).Seconds())
		desc := strings.ToLower(fmt.Sprint(d["descripcionRespuesta"]))
		if strings.Contains(desc, "captcha") {
			resultados["captcha rechazado"]++
		} else {
			resultados["captcha ACEPTADO"]++
		}
		tot = append(tot, time.Since(ini).Seconds())
	}
	med := func(v []float64) string {
		if len(v) == 0 {
			return "-"
		}
		sort.Float64s(v)
		return fmt.Sprintf("mediana %.2fs, máx %.2fs", v[len(v)/2], v[len(v)-1])
	}
	fmt.Printf("%d intentos | generar captcha: %s | OCR: %s | /auth: %s | intento completo: %s\n", n, med(gen), med(oc), med(au), med(tot))
	fmt.Println("resultados:", resultados)
}
