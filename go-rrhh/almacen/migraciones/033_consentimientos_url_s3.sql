-- 033_consentimientos_url_s3.sql
-- Cambia la columna firma de consentimientos_informados de MEDIUMBLOB a VARCHAR(500) para almacenar
-- únicamente la URL del PDF en Amazon S3 en lugar de los bytes de la imagen PNG.
--
-- Los registros previos que aún tenían bytes PNG binarios se limpian antes de cambiar el tipo.
-- Es SEGURA DE REPETIR (MariaDB 10.2 o superior).

UPDATE consentimientos_informados
   SET firma = ''
 WHERE HEX(LEFT(CAST(firma AS BINARY), 4)) = '89504E47';

ALTER TABLE consentimientos_informados
  MODIFY COLUMN firma VARCHAR(500) NOT NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (33, '033_consentimientos_url_s3', UTC_TIMESTAMP(3));
