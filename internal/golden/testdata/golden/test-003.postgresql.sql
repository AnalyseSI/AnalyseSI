DROP TABLE IF EXISTS commande ;
CREATE TABLE commande (
id_commande SERIAL NOT NULL,
date_commande TIMESTAMP,
PRIMARY KEY (id_commande) );

DROP TABLE IF EXISTS produit ;
CREATE TABLE produit (
id_produit SERIAL NOT NULL,
libelle_produit VARCHAR(30),
PRIMARY KEY (id_produit) );

DROP TABLE IF EXISTS compose ;
CREATE TABLE compose (
id_commande INT NOT NULL,
id_produit INT NOT NULL,
quantite INT,
PRIMARY KEY (id_commande, id_produit) );

ALTER TABLE compose ADD CONSTRAINT FK_compose_id_commande FOREIGN KEY (id_commande) REFERENCES commande (id_commande);
ALTER TABLE compose ADD CONSTRAINT FK_compose_id_produit FOREIGN KEY (id_produit) REFERENCES produit (id_produit);
