DROP TABLE IF EXISTS societe ;
CREATE TABLE societe (
id_societe SERIAL NOT NULL,
nom_societe VARCHAR(30),
PRIMARY KEY (id_societe) );

DROP TABLE IF EXISTS employe ;
CREATE TABLE employe (
id_employe SERIAL NOT NULL,
nom_employe VARCHAR(30),
id_societe INT NOT NULL,
PRIMARY KEY (id_employe) );

ALTER TABLE employe ADD CONSTRAINT FK_employe_id_societe FOREIGN KEY (id_societe) REFERENCES societe (id_societe);
