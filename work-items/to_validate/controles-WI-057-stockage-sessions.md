# Contrôles fonctionnels — WI-057

- [ ] Lancer Maki en plein écran avec `-record`, faire deux tours synthétiques et consulter `/session` après chaque réponse : le même identifiant et le dernier tour confirmé sont indiqués. Interrompre le troisième tour : le dernier point de reprise reste le deuxième et aucun fragment n’est enregistré.
- [ ] Lancer `/clear` en mode enregistré : le contexte est vide, l’ancienne session reste sur disque sous son identifiant et le nouvel identifiant est annoncé sans ambiguïté.
- [ ] Démarrer sans `-record` : `/session` indique qu’aucune reprise sur disque n’est possible et aucun fichier de session n’est créé.
- [ ] Fermer Maki en mode enregistré et examiner `~/.maki/sessions` : le fichier `.jsonl` ne contient pas le chemin du dossier de projet et le rattachement local est séparé dans le fichier `.project`. Changer de dossier de lancement laisse le journal lisible sous le même identifiant.
