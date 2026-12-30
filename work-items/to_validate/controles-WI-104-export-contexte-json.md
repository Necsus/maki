# Contrôles fonctionnels — WI-104

- [ ] Ouvrir `/context` après au moins un échange, puis appuyer sur `Ctrl+S` : une confirmation apparaît et un fichier `maki-context-….json` existe dans le dossier de téléchargement de l’utilisateur.
- [ ] Ouvrir ce fichier avec un outil JSON : il est valide et contient l’instruction de Maki, les consignes `AGENTS.md` actives, les définitions d’outils et les messages du prochain envoi dans le même ordre que `/context`, sans titres ni décorations de l’écran.
- [ ] Après un tour avec un appel d’outil, retrouver dans le JSON le nom, l’identifiant, les arguments et le résultat de chaque appel, y compris pour un lot de plusieurs appels.
- [ ] Appuyer une seconde fois sur `Ctrl+S` : un second fichier est créé sans modifier ni écraser le premier. Aucune requête au fournisseur n’est émise et le contexte affiché reste identique.
- [ ] Ouvrir `/stats` ou `/cost`, puis appuyer sur `Ctrl+S` : aucun fichier n’est créé. Revenir à `/context`, puis fermer avec `Échap` : le comportement reste inchangé.
- [ ] Rendre le dossier de téléchargement indisponible ou non inscriptible : l’échec est signalé clairement, aucun fichier partiel n’apparaît et aucune donnée du contexte n’est affichée dans l’erreur.
