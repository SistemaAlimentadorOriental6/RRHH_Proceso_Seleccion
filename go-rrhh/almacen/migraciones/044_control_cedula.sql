-- 044_control_cedula.sql
-- Una cédula solo se valida una vez: reservas_cedula (única por cédula) dice qué vacante puede
-- consultar las fuentes, y postulaciones.omision explica por qué otra aparición no se validó.
-- El historial anterior no se reescribe: la reserva nace a nombre de la postulación original la
-- primera vez que esa cédula vuelve a aparecer.
--
-- Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS reservas_cedula (
  cedula_hmac CHAR(64)    NOT NULL,
  oferta_id   BINARY(16)  NOT NULL,
  ficha_hash  CHAR(64)    NOT NULL,
  creada_en   DATETIME(3) NOT NULL,
  PRIMARY KEY (cedula_hmac),
  CONSTRAINT fk_reserva_oferta FOREIGN KEY (oferta_id) REFERENCES ofertas (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE postulaciones ADD COLUMN IF NOT EXISTS omision JSON NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (44, '044_control_cedula', UTC_TIMESTAMP(3));
