DROP TABLE IF EXISTS commande ;
CREATE TABLE commande (
id_commande INTEGER NOT NULL PRIMARY KEY,
date_commande TEXT );

DROP TABLE IF EXISTS produit ;
CREATE TABLE produit (
id_produit INTEGER NOT NULL PRIMARY KEY,
libelle_produit TEXT );

DROP TABLE IF EXISTS compose ;
CREATE TABLE compose (
id_commande INTEGER NOT NULL,
id_produit INTEGER NOT NULL,
quantite INTEGER,
PRIMARY KEY (id_commande, id_produit),
CONSTRAINT FK_compose_id_commande FOREIGN KEY (id_commande) REFERENCES commande (id_commande),
CONSTRAINT FK_compose_id_produit FOREIGN KEY (id_produit) REFERENCES produit (id_produit) );

