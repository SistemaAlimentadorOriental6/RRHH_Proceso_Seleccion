-- 013_conversacion_citacion.sql
-- Conversación de la citación por WhatsApp, visible en la pantalla de cada persona, y control de respuestas no válidas.
--
--   citaciones.intentos_no_validos  respuestas que no son una opción válida; al tercero la citación pasa a «cerrada»
--   citaciones.estado               se agrega «cerrada»: se cerró la conversación por no seguir el flujo
--   mensajes_citacion               cada mensaje enviado o recibido, en orden. El texto va cifrado (es de la persona).
--
-- Requiere MariaDB 10.2.22 o superior (DROP CONSTRAINT IF EXISTS). Es SEGURA DE REPETIR.

ALTER TABLE citaciones
  ADD COLUMN IF NOT EXISTS intentos_no_validos TINYINT UNSIGNED NOT NULL DEFAULT 0;

ALTER TABLE citaciones DROP CONSTRAINT IF EXISTS ck_citacion_estado;
ALTER TABLE citaciones ADD CONSTRAINT ck_citacion_estado CHECK (estado IN ('pendiente_envio','invitada','confirmada','rechazada',
  'esperando_opcion','sin_disponibilidad','error_envio','cerrada'));

CREATE TABLE IF NOT EXISTS mensajes_citacion (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  postulacion_id BINARY(16)      NOT NULL,
  sentido        VARCHAR(10)     NOT NULL,              -- saliente | entrante
  tipo           VARCHAR(20)     NOT NULL,              -- plantilla | texto | boton
  contenido      VARBINARY(4096) NOT NULL,              -- cifrado con RRHH_CLAVE_CIFRADO
  creado_en      DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  KEY ix_mensajes_citacion_postulacion (postulacion_id, id),
  CONSTRAINT ck_mensajes_citacion_sentido CHECK (sentido IN ('saliente','entrante')),
  CONSTRAINT fk_mensajes_citacion_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (13, '013_conversacion_citacion', UTC_TIMESTAMP(3));
