-- 045_personas_vistas.sql
-- Marca «visto» por usuario: cada persona de RRHH marca qué candidatos ya revisó para no volver a verlos.
-- Es por persona (no por postulación): vale en todas las vacantes donde aparezca.
--
-- Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS personas_vistas (
  usuario    VARCHAR(254) NOT NULL,
  persona_id BINARY(16)   NOT NULL,
  visto_en   DATETIME(3)  NOT NULL,
  PRIMARY KEY (usuario, persona_id),
  CONSTRAINT fk_vista_persona FOREIGN KEY (persona_id) REFERENCES personas (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (45, '045_personas_vistas', UTC_TIMESTAMP(3));
