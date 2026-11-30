-- 015_usuarios_rol.sql
-- Rol de cada usuario: 'rrhh' (el equipo, ve todo) o 'candidato' (cuenta que se crea sola al confirmar su asistencia
-- y solo ve la prueba de conocimiento). Los usuarios que ya existen quedan como 'rrhh'.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.1.4 o superior).

ALTER TABLE usuarios
  ADD COLUMN IF NOT EXISTS rol VARCHAR(20) NOT NULL DEFAULT 'rrhh' AFTER cargo;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (15, '015_usuarios_rol', UTC_TIMESTAMP(3));
