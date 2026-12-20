# Recette du WI-013

Dans Maki, ouvre `/provider`, choisis Ollama, puis un modèle installé. L’outil est proposé si Ollama annonce `tools` pour ce modèle. Utilise uniquement des questions et chemins fictifs. Si aucun modèle ne propose l’outil ou si le modèle répond seulement en texte à la demande de lecture, laisse le contrôle correspondant décoché.

- [ ] Ouvrir `/context` sur un modèle compatible : le schéma `read` apparaît dans une section distincte des instructions et des échanges.
- [ ] Demander les deux premières lignes de `fictif.txt` : si le modèle appelle `read`, le nom et les arguments apparaissent avec le statut **non exécuté**, sans contenu de fichier ni seconde inférence. Ouvrir `/context` : ni la demande de lecture ni l’appel d’outil ne figurent parmi les échanges du prochain envoi. En cas de doute sur la relance, refaire l’essai avec `-debug` et vérifier qu’un seul `POST /v1/responses` correspond à la question.
- [ ] Poser une question ordinaire, par exemple « Combien font 2 + 2 ? » : si le modèle répond sans appel, le texte est lisible et l’échange apparaît dans `/context`.
