DROP TABLE IF EXISTS etudiant ;
CREATE TABLE etudiant (
id_etudiant SERIAL NOT NULL,
nom_etudiant VARCHAR(30),
PRIMARY KEY (id_etudiant) );

DROP TABLE IF EXISTS langue ;
CREATE TABLE langue (
id_langue SERIAL NOT NULL,
nom_langue VARCHAR(30),
PRIMARY KEY (id_langue) );

DROP TABLE IF EXISTS niveau ;
CREATE TABLE niveau (
id_niveau SERIAL NOT NULL,
nom_niveau VARCHAR(30),
PRIMARY KEY (id_niveau) );

DROP TABLE IF EXISTS parle ;
CREATE TABLE parle (
id_etudiant INT NOT NULL,
id_langue INT NOT NULL,
id_niveau INT NOT NULL,
PRIMARY KEY (id_etudiant, id_langue, id_niveau) );

ALTER TABLE parle ADD CONSTRAINT FK_parle_id_etudiant FOREIGN KEY (id_etudiant) REFERENCES etudiant (id_etudiant);
ALTER TABLE parle ADD CONSTRAINT FK_parle_id_langue FOREIGN KEY (id_langue) REFERENCES langue (id_langue);
ALTER TABLE parle ADD CONSTRAINT FK_parle_id_niveau FOREIGN KEY (id_niveau) REFERENCES niveau (id_niveau);
