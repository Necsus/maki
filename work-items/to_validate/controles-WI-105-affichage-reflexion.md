# Contrôles fonctionnels — WI-105

- [ ] Avec un modèle qui diffuse une réflexion (par exemple llama.cpp ou Ollama avec réflexion activée, ou un modèle distant qui expose un résumé), envoyer une question : la réflexion apparaît progressivement dans un bloc « Réflexion » distinct, puis la réponse s’affiche séparément.
- [ ] Ouvrir `/context` après ce tour : la réflexion n’y figure pas. Poser une nouvelle question : le prochain envoi ne la contient pas et elle ne réapparaît pas dans la réponse.
- [ ] Interrompre avec `Échap` pendant la réflexion : l’affichage cesse et aucun tour incomplet n’entre dans la conversation. `/clear` efface aussi les réflexions affichées.
- [ ] Avec un modèle qui n’envoie pas de réflexion : l’affichage reste inchangé.
- [ ] Relancer avec `NO_COLOR=1` et réduire la largeur du terminal : la réflexion reste lisible et distincte de la réponse.
- [ ] Lancer avec `-debug` sur un tour contenant une réflexion : le texte de la réflexion n’apparaît pas dans les traces.
