package notificaciones

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
)

// servidorSMTPFalso acepta un correo en local y entrega lo recibido en DATA.
func servidorSMTPFalso(t *testing.T) (host, puerto string, recibido <-chan string, sobre <-chan []string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	canal := make(chan string, 1)
	rcpt := make(chan []string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		responder := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		responder("220 prueba")
		var datos strings.Builder
		var destinos []string
		enDatos := false
		for {
			linea, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case enDatos && linea == ".\r\n":
				enDatos = false
				canal <- datos.String()
				responder("250 ok")
			case enDatos:
				datos.WriteString(linea)
			case strings.HasPrefix(linea, "DATA"):
				rcpt <- destinos
				enDatos = true
				responder("354 siga")
			case strings.HasPrefix(linea, "RCPT TO:"):
				destinos = append(destinos, strings.TrimSpace(strings.TrimPrefix(linea, "RCPT TO:")))
				responder("250 ok")
			case strings.HasPrefix(linea, "QUIT"):
				responder("221 chao")
				return
			default:
				responder("250 ok")
			}
		}
	}()
	host, puerto, _ = net.SplitHostPort(l.Addr().String())
	return host, puerto, canal, rcpt
}

func TestSMTPEnviaAdjuntos(t *testing.T) {
	host, puerto, recibido, sobre := servidorSMTPFalso(t)
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0, 1, 2, 250}, 500)...)
	err := NuevoSMTP(ConfigSMTP{Host: host, Puerto: puerto, Remitente: "rrhh@x.co"}).Enviar(context.Background(), Mensaje{
		Destino: "predilabor@x.co", Asunto: "Solicitud", Cuerpo: "texto", HTML: "<p>html</p>",
		Copias:   []string{"uno@x.co", "dos@x.co", "UNO@x.co", "predilabor@x.co"},
		Adjuntos: []Adjunto{{Nombre: "prueba-psicosensometrica-123.pdf", Tipo: "application/pdf", Datos: pdf}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-recibido))
	if err != nil {
		t.Fatal(err)
	}
	tipo, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if destinos := strings.Join(<-sobre, ","); destinos != "<predilabor@x.co>,<uno@x.co>,<dos@x.co>" {
		t.Fatalf("destinatarios SMTP inesperados: %s", destinos)
	}
	copias, errCopias := m.Header.AddressList("Cc")
	if errCopias != nil || len(copias) != 2 || copias[0].Address != "uno@x.co" || copias[1].Address != "dos@x.co" {
		t.Fatalf("copias inesperadas: %v (%v)", copias, errCopias)
	}
	if err != nil || tipo != "multipart/mixed" {
		t.Fatalf("sobre: %q %v", tipo, err)
	}
	lector := multipart.NewReader(m.Body, params["boundary"])
	cuerpo, err := lector.NextPart()
	if err != nil || !strings.HasPrefix(cuerpo.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatalf("primera parte: %v %v", cuerpo, err)
	}
	_, _ = io.Copy(io.Discard, cuerpo)
	adjunto, err := lector.NextPart()
	if err != nil || adjunto.FileName() != "prueba-psicosensometrica-123.pdf" {
		t.Fatalf("adjunto: %v", err)
	}
	datos, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, adjunto))
	if err != nil || !bytes.Equal(datos, pdf) {
		t.Fatalf("el PDF llegó distinto: %d bytes, %v", len(datos), err)
	}
	if _, err := lector.NextPart(); err != io.EOF {
		t.Fatalf("sobra una parte: %v", err)
	}
}
