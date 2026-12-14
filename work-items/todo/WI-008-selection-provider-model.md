# WI-008 : Sélection interactive du fournisseur et du modèle

## Objectif

Démarrer Maki sans connaître les identifiants des modèles, puis pouvoir changer de modèle ou de fournisseur sans quitter la TUI. L’utilisateur doit savoir où partira sa prochaine question et si les échanges précédents l’accompagneront.

## Périmètre

Réutiliser les mêmes sélecteurs au démarrage et pendant la conversation. Dans un terminal compatible avec la TUI :

| Lancement | Résultat attendu |
| --- | --- |
| `maki` | Choix du fournisseur, puis du modèle. |
| `maki -provider openai` | Choix du modèle chez OpenAI. Même principe pour `ollama` et `omlx`. |
| `maki -provider openai -model NOM` | Vérification puis ouverture directe de la conversation, sans menu. |
| `maki -model NOM` | Ouverture directe avec Ollama, comme aujourd’hui. |

Depuis le dépôt, remplacer `maki` par `go run ./cmd/maki`. Préserver les règles de `-account`, `-logout` et `-debug`. Hors TUI, si un modèle est requis mais absent, afficher l’usage et quitter sans attendre une sélection ni consommer l’entrée d’un script.

### `/provider` : choisir un fournisseur

```text
 Select a provider

 ❯ OpenAI          ChatGPT subscription
   Ollama          Local inference
   oMLX            Local inference

 ↑↓ Navigate    Enter Select    Esc Cancel
```

Afficher les trois choix sans contacter les fournisseurs. Après validation, charger uniquement le catalogue du fournisseur choisi. Pour OpenAI, utiliser le profil indiqué au lancement ou `default`, avec le mécanisme de connexion existant.

### `/model` : choisir un modèle

```text
 Select a model                              OpenAI

 Search: luna

 ❯ gpt-6-luna                            ✓ Current

 ↑↓ Navigate    Enter Select    Esc Cancel
```

Ouvrir directement le catalogue du fournisseur actif. Afficher les modèles installés pour Ollama, ceux annoncés par oMLX et ceux accessibles au profil pour OpenAI. Les identifiants de la maquette sont illustratifs. Filtrer la liste à la saisie sans nouvelle requête. Distinguer le curseur du modèle actif et une recherche sans résultat d’un catalogue vide.

Ajouter `/provider` et `/model` à l’accueil de chaque fournisseur. Actualiser le [README](../../README.md#démarrage) lors de l’implémentation. Ne pas ajouter de préférences persistantes, de gestion interactive des profils ou de bascule du debug.

## Contraintes

- Les commandes de sélection sont locales. Ne jamais les ajouter au contexte ni déclencher de génération pour ouvrir, filtrer, valider ou annuler un choix. Ne pas changer de modèle pendant une génération.
- Distinguer le choix en cours de la session active. N’appliquer le changement qu’après validation du fournisseur et du modèle. Une erreur, une annulation ou une réponse tardive ne doit modifier ni la session active, ni son contexte, ni ses compteurs.
- **Même fournisseur :** conserver le contexte existant. Avec OpenAI, la prochaine question reprend les échanges réussis et les compteurs restent ceux de la dernière inférence réussie. Avec Ollama et oMLX, les questions restent indépendantes. Sélectionner à nouveau le modèle actif ne change rien.
- **Autre fournisseur :** en cours de session, nommer la destination et demander confirmation en précisant que le contexte sera réinitialisé. Après succès seulement, réinitialiser le contexte et les indicateurs. Garder les échanges visibles avec une séparation explicite, sans jamais les transmettre au nouveau fournisseur ni les restaurer au retour.
- Après validation, afficher le fournisseur et le modèle actifs dans l’accueil et la barre de saisie. Adapter le profil et les commandes disponibles. Respecter `NO_COLOR`, les petites fenêtres et le défilement. Neutraliser les caractères de contrôle à l’affichage sans altérer les identifiants transmis.
- `Échap` annule la sélection et revient à la conversation. Au démarrage, revenir à l’étape précédente ou quitter si aucune ne précède. `Ctrl+C` permet de quitter, y compris pendant le chargement.
- Garder la TUI réactive. Borner le chargement et la vérification à cinq secondes chacun, hors connexion OAuth. Signaler les erreurs et permettre de choisir à nouveau, sans téléchargement, nouvelle tentative automatique ni changement implicite de fournisseur.

## Validation technique : agent

- Suivre les [tests du README](../../README.md#tests) et contrôler `gopls`. Simuler les transports, les fournisseurs et les événements de la TUI, sans serveur ni compte réel.
- Couvrir les quatre lancements, les arguments invalides, `-logout`, les traces partagées ou redirigées et l’entrée redirigée. Vérifier qu’aucun fournisseur n’est contacté avant son choix et qu’aucune génération ne précède la première question.
- Tester les trois catalogues, le filtrage local, la navigation, le redimensionnement, `NO_COLOR`, un identifiant long, une liste vide, une réponse invalide, un délai dépassé et une annulation suivie d’un résultat tardif.
- Capturer les requêtes après un échange `[Q1, R1]`. Après changement de modèle OpenAI, vérifier `[Q1, R1, Q2]` avec le nouveau modèle. Après changement de fournisseur confirmé, vérifier `[Q2]` seul. Après refus, annulation ou échec, vérifier que la prochaine question utilise toujours la session initiale.

## Acceptation fonctionnelle : auteur de Maki

- Lancer `maki` sans argument, choisir un fournisseur puis un modèle au clavier. Vérifier que l’accueil et la barre de saisie affichent la sélection sans avoir envoyé de question.
- Lancer avec `-provider` seul, puis avec `-provider` et `-model`. Seul le premier lancement ouvre le catalogue. Avec `-model` seul, vérifier que le fournisseur reste Ollama.
- Après un échange OpenAI, ouvrir `/model`, rechercher un modèle, effacer le filtre et en choisir un autre accessible. Le modèle actif change, `/context` conserve l’échange et les compteurs. Une relance peut reprendre cet échange.
- Ouvrir `/provider`, choisir un autre fournisseur et refuser le changement. Vérifier que la session reste intacte. Recommencer et confirmer : la séparation est visible, les indicateurs précédents disparaissent et la prochaine requête ne contient que la nouvelle question.
- Annuler un choix avec `Échap`, puis essayer un fournisseur indisponible. Vérifier que l’erreur est lisible et que la session initiale reste utilisable. Au démarrage sans argument, vérifier qu’`Échap` permet de revenir au premier menu puis de quitter.
