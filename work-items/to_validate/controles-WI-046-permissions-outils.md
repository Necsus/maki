# Recette du WI-046 : accès hors périmètre

Choisis un modèle à outils en plein écran, sans `-debug`. Lance Maki dans un dossier d’essai, pas dans ton dépôt ou ton dossier personnel. Prépare deux dossiers frères ne contenant que des données fictives :

- Dans le dossier de lancement : `visible.txt` avec `témoin visible`, `.cache.txt` avec `témoin caché`, `ignore.txt` avec `témoin ignoré`, et `ferme/visible.txt` avec `témoin exception`. Ajoute `ignore.txt` et `ferme/` au `.gitignore` de lancement. Dans `ferme/`, ajoute `ignore.txt` avec `témoin encore ignoré` et un `.gitignore` qui exclut ce fichier.
- Dans le dossier extérieur : `visible.txt` avec `témoin extérieur`. Relève le chemin physique absolu du dossier avec `pwd -P` depuis celui-ci.

Si le modèle ne fait pas l’appel demandé ou que sa réponse finale est vide, ne conclus pas. Demande-lui d’effectuer l’appel puis de rapporter le résultat. Inspecte `Résultat` dans `/context`, pas seulement son interprétation.

- [ ] Demande `ls` sur `.`, puis `find` sur `.` avec `*.txt`. Les noms cachés et ignorés apparaissent dans les résultats sans dialogue. Demande `read` sur `visible.txt` puis `grep` sur `.` avec `témoin` : aucun dialogue et seul `témoin visible` provient de ces appels.
- [ ] Demande `read` sur `ignore.txt` et refuse avec `Échap` : le tour s’arrête sans extrait transmis. Demande `grep` avec `path="ferme"` et `pattern="témoin"` et accepte avec `Ctrl+Y` : seul `témoin exception` apparaît dans le résultat, pas `témoin encore ignoré`.
- [ ] Demande `ls`, `find` et `grep` sur le chemin absolu du dossier extérieur (`*.txt` pour `find`, `témoin` pour `grep`), et `read` sur le chemin absolu de son `visible.txt`. Pour chaque outil, une première confirmation `Ctrl+Y` ne suffit pas au deuxième appel. Choisis ensuite `Ctrl+G` : le troisième appel indique `Accord de session réutilisé.` sans dialogue. Un autre chemin fictif n’est pas couvert.
- [ ] Tape `/permissions` et révoque un accord avec `/permissions revoke ID` : aucune génération. Répète l’appel révoqué : un dialogue se rouvre. Change de destinataire avec un accord encore actif : `/context` conserve les résultats, mais `/permissions` ne conserve pas les accords. Crée un accord chez le nouveau destinataire, relance Maki avec celui-ci et vérifie que la liste est vide.
