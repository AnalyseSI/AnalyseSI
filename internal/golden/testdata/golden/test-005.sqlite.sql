DROP TABLE IF EXISTS animateur ;
CREATE TABLE animateur (
id_animateur INTEGER NOT NULL PRIMARY KEY,
nom_animateur TEXT );

DROP TABLE IF EXISTS groupe ;
CREATE TABLE groupe (
id_groupe INTEGER NOT NULL PRIMARY KEY,
nom_groupe TEXT,
id_animateur INTEGER NOT NULL UNIQUE,
CONSTRAINT FK_groupe_id_animateur FOREIGN KEY (id_animateur) REFERENCES animateur (id_animateur) );

