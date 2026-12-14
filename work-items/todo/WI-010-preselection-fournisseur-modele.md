# WI-010 : Présélectionner le dernier fournisseur et le dernier modèle choisis

## Objectif

Retrouver au lancement de Maki le dernier couple fournisseur et modèle validé dans les menus, même si aucune question n’a été envoyée. L’utilisateur garde la main sur le choix et chaque conversation démarre avec un contexte vide.

## Périmètre

- Compléter les sélecteurs du WI-008 au démarrage et pendant la conversation. La mémorisation est propre à l’utilisateur du système, indépendamment du dossier de lancement.
- Écrire avec `encoding/json` un seul fichier `maki/state.json` sous le répertoire renvoyé par [`os.UserConfigDir()`](https://pkg.go.dev/os#UserConfigDir). Exemple de contenu complet :

  ```json
  {
    "provider": "omlx",
    "model": "gemma-4-26b-a4b-it-4bit"
  }
  ```

- À l’implémentation, documenter l’emplacement du fichier et le comportement des menus dans le [README](../../README.md#démarrage).
- Ne pas créer de `config.json`, de gestionnaire générique de configuration ni de nouvelle dépendance. Ne pas modifier le stockage des accès.

## Contraintes

- Enregistrer les deux identifiants ensemble lorsque Maki accepte une sélection interactive, au démarrage ou depuis `/provider` ou `/model`. Attendre la réussite de la vérification requise, pas la première inférence. Choisir seulement un fournisseur, parcourir la liste, annuler ou recevoir un résultat tardif ou en erreur ne modifie pas le dernier choix.
- Sans argument, surligner le fournisseur mémorisé. Après choix du fournisseur, surligner le modèle mémorisé uniquement si le fournisseur correspond et si l’identifiant exact figure dans le catalogue. Sinon, conserver le choix initial habituel du menu. Ne jamais activer automatiquement la sélection ni déclencher de connexion à partir du fichier.
- Les arguments restent prioritaires. Avec `-provider` seul, ouvrir le catalogue demandé et appliquer la même règle de présélection. Avec `-model` seul, conserver Ollama. Un lancement direct avec `-model`, un script et `-logout` ne remplacent pas le choix mémorisé. Hors TUI, le fichier ne remplace pas un argument obligatoire.
- Distinguer le choix mémorisé de la session active : en cours de conversation, le modèle actif reste prioritaire dans les menus. `/clear` ne modifie pas le fichier. N’y écrire ni profil, ni secret, ni message, ni compteur, ni trace.
- Un fichier absent, illisible, invalide ou incomplet, ou un fournisseur inconnu, ne bloque pas Maki. Revenir aux menus habituels sans réécrire le fichier avant une sélection réussie. Remplacer le fichier atomiquement. Si l’écriture échoue, préserver le fichier précédent, signaler que le choix n’a pas été mémorisé et laisser la session utilisable.

## Validation technique : agent

- Suivre les [tests du README](../../README.md#tests) et contrôler `gopls`. Utiliser des répertoires temporaires et des fournisseurs simulés, sans toucher à la configuration réelle, au trousseau ni à un serveur.
- Simuler deux lancements séparés par un choix validé sans génération. Vérifier les deux seuls champs JSON, la position des curseurs, l’absence d’activation automatique et le contexte vide. Refaire après un changement de modèle puis de fournisseur.
- Couvrir les arguments prioritaires, l’entrée redirigée, la disparition du modèle, un identifiant identique chez deux fournisseurs et les erreurs de lecture ou d’écriture. Vérifier que les sélections annulées, échouées ou tardives ne remplacent pas le dernier choix.

## Acceptation fonctionnelle : auteur de Maki

- Lancer `go run ./cmd/maki`, choisir un fournisseur et un modèle qui ne sont pas en tête de liste, puis quitter sans poser de question. Relancer sans argument : chaque menu surligne le choix précédent et attend `Entrée`.
- Après un échange non sensible, changer de modèle avec `/model` ou de fournisseur avec `/provider`, puis quitter. Au lancement suivant, retrouver le nouveau couple. Après validation, `/context` indique un contexte vide et `state.json` ne contient que `provider` et `model`.
- Ouvrir un autre catalogue puis annuler sans choisir de modèle. Relancer sans argument : le dernier couple validé reste présélectionné.
- Lancer Maki avec `-provider` et `-model` pour un autre couple accessible. La conversation s’ouvre directement avec ce couple. Quitter sans passer par un sélecteur et relancer sans argument : la dernière sélection interactive reste présélectionnée.
