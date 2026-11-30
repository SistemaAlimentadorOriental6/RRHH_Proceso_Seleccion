-- 034_citaciones_contrato.sql
-- Citación a firma de contrato enviada por WhatsApp (Notificación Exámenes Médicos > Citación a firma de contrato).
-- Una fila por postulación: reenviar la citación actualiza el día y la hora, no duplica a la persona.
-- Alimenta el calendario "Asistencia Firma contrato".
-- Es OPCIONAL para arrancar el programa: sin ella el envío funciona, pero la persona no aparece en el calendario.
-- Es SEGURA DE REPETIR (MariaDB 10.2 o superior).

CREATE TABLE IF NOT EXISTS citaciones_contrato (
  id             BINARY(16)  NOT NULL,
  postulacion_id BINARY(16)  NOT NULL,
  fecha          DATE        NOT NULL,
  hora           TIME        NOT NULL,
  enviada_en     DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_citacion_contrato_postulacion (postulacion_id),
  KEY ix_citacion_contrato_fecha (fecha),
  CONSTRAINT fk_citacion_contrato_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (34, '034_citaciones_contrato', UTC_TIMESTAMP(3));
