# Contrôles fonctionnels — WI-106

- [ ] Lancer Maki sous Windows dans un dossier de données fictives puis ouvrir `/tools` : `read`, `ls`, `find` et `grep` sont indiqués disponibles, tandis que `edit` et `write` restent indisponibles.
- [ ] Demander de trouver un fichier fictif avec `find` puis de le lire avec `read` : les deux outils s’exécutent sans demande d’accord pour lancer `powershell` dans le dossier de lancement, et `/stats` affiche des colonnes stables.
- [ ] Demander la lecture d’un fichier exclu par `.agentignore` : Maki demande un accord ponctuel, ou refuse sans accord.
- [ ] Demander la lecture d’un fichier hors du dossier de lancement : Maki demande un accord ponctuel, ou refuse sans accord.
