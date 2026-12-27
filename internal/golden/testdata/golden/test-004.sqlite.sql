DROP TABLE IF EXISTS etudiant ;
CREATE TABLE etudiant (
id_etudiant INTEGER NOT NULL PRIMARY KEY,
nom_etudiant TEXT );

DROP TABLE IF EXISTS langue ;
CREATE TABLE langue (
id_langue INTEGER NOT NULL PRIMARY KEY,
nom_langue TEXT );

DROP TABLE IF EXISTS niveau ;
CREATE TABLE niveau (
id_niveau INTEGER NOT NULL PRIMARY KEY,
nom_niveau TEXT );

DROP TABLE IF EXISTS parle ;
CREATE TABLE parle (
id_etudiant INTEGER NOT NULL,
id_langue INTEGER NOT NULL,
id_niveau INTEGER NOT NULL,
PRIMARY KEY (id_etudiant, id_langue, id_niveau),
CONSTRAINT FK_parle_id_etudiant FOREIGN KEY (id_etudiant) REFERENCES etudiant (id_etudiant),
CONSTRAINT FK_parle_id_langue FOREIGN KEY (id_langue) REFERENCES langue (id_langue),
CONSTRAINT FK_parle_id_niveau FOREIGN KEY (id_niveau) REFERENCES niveau (id_niveau) );

