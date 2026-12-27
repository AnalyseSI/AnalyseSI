DROP TABLE IF EXISTS societe ;
CREATE TABLE societe (
id_societe INT NOT NULL AUTO_INCREMENT,
nom_societe VARCHAR(30),
PRIMARY KEY (id_societe) ) ENGINE=InnoDB;

DROP TABLE IF EXISTS employe ;
CREATE TABLE employe (
id_employe INT NOT NULL AUTO_INCREMENT,
nom_employe VARCHAR(30),
id_societe INT NOT NULL,
PRIMARY KEY (id_employe) ) ENGINE=InnoDB;

ALTER TABLE employe ADD CONSTRAINT FK_employe_id_societe FOREIGN KEY (id_societe) REFERENCES societe (id_societe);
