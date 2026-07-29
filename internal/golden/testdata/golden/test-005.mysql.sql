DROP TABLE IF EXISTS animateur ;
CREATE TABLE animateur (
id_animateur INT NOT NULL AUTO_INCREMENT,
nom_animateur VARCHAR(30),
PRIMARY KEY (id_animateur) ) ENGINE=InnoDB;

DROP TABLE IF EXISTS groupe ;
CREATE TABLE groupe (
id_groupe INT NOT NULL AUTO_INCREMENT,
nom_groupe VARCHAR(30),
id_animateur INT NOT NULL UNIQUE,
PRIMARY KEY (id_groupe) ) ENGINE=InnoDB;

ALTER TABLE groupe ADD CONSTRAINT FK_groupe_id_animateur FOREIGN KEY (id_animateur) REFERENCES animateur (id_animateur);
