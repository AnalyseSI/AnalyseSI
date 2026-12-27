DROP TABLE IF EXISTS societe ;
CREATE TABLE societe (
id_societe INTEGER NOT NULL PRIMARY KEY,
nom_societe TEXT );

DROP TABLE IF EXISTS employe ;
CREATE TABLE employe (
id_employe INTEGER NOT NULL PRIMARY KEY,
nom_employe TEXT,
id_societe INTEGER NOT NULL,
CONSTRAINT FK_employe_id_societe FOREIGN KEY (id_societe) REFERENCES societe (id_societe) );

