-- 043_tipos_motivo.sql
-- Amplía ck_motivos_tipo con 'edad', 'reintegro' e 'incidente', que el programa ya guarda.
-- Sin esto la base rechaza la transacción completa y ese candidato no se guarda.
--
-- Sin IF EXISTS para que sirva en MariaDB y en MySQL 8.0.19 o superior. Es SEGURA DE REPETIR
-- (la restricción existe desde 001 y se vuelve a crear con el mismo nombre).

ALTER TABLE postulacion_motivos DROP CONSTRAINT ck_motivos_tipo;
ALTER TABLE postulacion_motivos ADD CONSTRAINT ck_motivos_tipo
  CHECK (tipo IN ('genero','cedula','edad','reintegro','incidente','eps','runt','simit','pendiente'));

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (43, '043_tipos_motivo', UTC_TIMESTAMP(3));
