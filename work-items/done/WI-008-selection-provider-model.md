# WI-008 : Sélection interactive du fournisseur et du modèle

## Objectif

Démarrer Maki sans connaître les identifiants des modèles, puis pouvoir changer de modèle ou de fournisseur sans quitter la TUI. L’utilisateur doit savoir où partira sa prochaine question et si les échanges précédents l’accompagneront.

## Périmètre

Réutiliser le même panneau au démarrage et pendant la conversation. Le panneau prend la place de l’éditeur et laisse la conversation visible quand la hauteur du terminal le permet. Dans un terminal compatible avec la TUI :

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

 ❯ OpenAI
   Ollama ✓
   oMLX

 ↑↓ Navigate    Enter Select    Esc Cancel
```

Afficher seulement les noms et une coche verte lorsque l’accès est vérifié (coche sans couleur avec `NO_COLOR`). À l’ouverture du menu, sonder en parallèle les catalogues locaux Ollama et oMLX avec un délai d’une seconde chacun. Cocher uniquement si le catalogue contient au moins un modèle. Une ligne sans coche reste sélectionnable. `F1` sur une ligne locale ouvre la documentation officielle sans lancer le serveur ; si le navigateur ne s’ouvre pas, afficher l’adresse.

Ne pas sonder OpenAI à l’ouverture. Sélectionner la ligne OpenAI réutilise le profil indiqué au lancement ou `default`, sans choix de profil ni confirmation dans Maki. Si une connexion est nécessaire, ouvrir le navigateur avec le mécanisme existant : l’autorisation reste demandée par ChatGPT. Cocher OpenAI après vérification de l’accès. Une coche n’atteste pas qu’une génération réussira. Après le choix d’un fournisseur, recharger son catalogue pour la sélection.

`Ctrl+D` sur la ligne OpenAI propose de déconnecter ce profil, avec Annuler sélectionné par défaut. Réutiliser la déconnexion existante et signaler un éventuel échec de révocation. Retirer la coche dès confirmation ; si OpenAI est actif, ne plus envoyer de questions à ce fournisseur tant qu’une reconnexion explicite n’a pas rétabli l’accès. Garder la conversation et ne pas changer de fournisseur. Maki ne gère ni la suppression ni la révocation de la clé oMLX.

Au démarrage comme en cours de conversation, ouvrir directement le sélecteur de modèles après le choix du fournisseur. Surligner le modèle actif s’il figure dans le catalogue du fournisseur actif, sinon le premier modèle dans l’ordre renvoyé. Ne rien appliquer avant un choix explicite. Resélectionner le modèle actif actualise le catalogue pour `/model` sans changer la session. Un catalogue vide ou un échec laisse la session intacte.

Vérifier le modèle choisi avant de basculer, même s’il appartient à un autre fournisseur. Ne pas demander de confirmation supplémentaire ni afficher d’avertissement lors du changement.

### `/model` : choisir un modèle

```text
 Select a model                              OpenAI

 Search: luna

 ❯ gpt-6-luna                            ✓ Current

 ↑↓ Navigate    Enter Select    Esc Cancel
```

Ouvrir le catalogue du fournisseur actif. Réutiliser le catalogue déjà chargé, le charger s’il est absent, et passer par `/provider` pour l’actualiser. Afficher les modèles installés pour Ollama, ceux annoncés par oMLX et ceux accessibles au profil pour OpenAI. Les identifiants de la maquette sont illustratifs. Filtrer la liste à la saisie sans nouvelle requête. Distinguer le curseur du modèle actif et une recherche sans résultat d’un catalogue vide.

Ajouter `/provider` et `/model` à l’accueil de chaque fournisseur. Actualiser le [README](../../README.md#démarrage) lors de l’implémentation. Ne pas ajouter de préférences persistantes, de gestion interactive des profils ou de bascule du debug.

## Contraintes

- Les commandes de sélection sont locales. Ne jamais les ajouter au contexte ni déclencher de génération pour ouvrir, filtrer, valider ou annuler un choix. Ne pas changer de modèle pendant une génération.
- Distinguer le choix en cours de la session active. N’appliquer le changement qu’après validation du fournisseur et du modèle. Une erreur, une annulation ou une réponse tardive ne doit modifier ni la session active, ni son contexte, ni ses compteurs.
- Conserver les échanges réussis et les compteurs de la dernière inférence après tout changement de modèle ou de fournisseur. La prochaine question reprend ce même contexte, même lors d’un passage du local à OpenAI. Le choix n’envoie pas de messages. Seul `/clear` réinitialise le contexte en cours de session. Cette règle remplace celle annoncée pour le WI-008 dans le [WI-009](../done/WI-009-contexte-multifournisseur.md).
- Signaler le changement de fournisseur dans la conversation visible sans ajouter la mention au contexte. Sélectionner à nouveau le modèle actif ne change rien.
- Après validation, afficher le fournisseur et le modèle actifs dans l’accueil et la barre de saisie. Adapter le profil et les commandes disponibles. Respecter `NO_COLOR`, les petites fenêtres et le défilement. Neutraliser les caractères de contrôle à l’affichage sans altérer les identifiants transmis.
- `Échap` annule la sélection et revient à la conversation. Au démarrage, revenir à l’étape précédente ou quitter si aucune ne précède. `Ctrl+C` permet de quitter, y compris pendant le chargement.
- Garder la TUI réactive. Borner le chargement et la vérification à cinq secondes chacun, hors connexion OAuth. Signaler les erreurs et permettre de choisir à nouveau, sans téléchargement, nouvelle tentative automatique ni changement implicite de fournisseur.

## Validation technique : agent

- Suivre les [tests du README](../../README.md#tests) et contrôler `gopls`. Simuler les transports, les fournisseurs et les événements de la TUI, sans serveur ni compte réel.
- Couvrir les quatre lancements, les arguments invalides, `-logout`, les traces partagées ou redirigées et l’entrée redirigée. À l’ouverture du sélecteur, vérifier que les deux sondages restent sur les routes de catalogue locales et qu’aucun appel OpenAI ne précède le choix explicite. Vérifier qu’aucune génération ne précède la première question.
- Simuler `F1`, l’annulation du chargement OpenAI, la déconnexion confirmée et l’échec partiel d’une révocation. Vérifier les coches, la conservation de la conversation et l’absence d’envoi à OpenAI après déconnexion tant que l’accès n’a pas été rétabli.
- Tester les trois catalogues, le premier modèle selon l’ordre reçu, le rafraîchissement du fournisseur actif, le filtrage local, la navigation, la visibilité de la conversation, le redimensionnement, `NO_COLOR`, un identifiant long, une liste vide, une réponse invalide, un délai dépassé et une annulation suivie d’un résultat tardif.
- Capturer les requêtes après un échange `[Q1, R1]`. Après changement de modèle ou de fournisseur, vérifier `[Q1, R1, Q2]` avec la nouvelle sélection et des compteurs inchangés avant la relance. Après annulation ou échec, vérifier que la prochaine question utilise toujours la session initiale. Après `/clear`, vérifier que la prochaine requête ne contient que la nouvelle question.

## Acceptation fonctionnelle : auteur de Maki

- Lancer `maki` sans argument, choisir un fournisseur puis un modèle au clavier. Vérifier que l’accueil et la barre de saisie affichent la sélection sans avoir envoyé de question.
- Lancer avec `-provider` seul, puis avec `-provider` et `-model`. Seul le premier lancement ouvre le catalogue. Avec `-model` seul, vérifier que le fournisseur reste Ollama.
- Après un échange OpenAI, ouvrir `/model` et vérifier que l’échange reste visible au-dessus du panneau. Rechercher un modèle, effacer le filtre et en choisir un autre accessible. Le modèle actif change, `/context` conserve l’échange et les compteurs. Vérifier dans la trace que le prochain `input` reprend cet échange. Refaire le contrôle avec un fournisseur local qui propose deux modèles.
- Après un échange non sensible, ouvrir `/provider` et choisir un autre fournisseur. Le catalogue s’ouvre avec son premier modèle surligné, sans l’activer. Choisir un autre modèle : il devient actif après vérification, sans confirmation supplémentaire. Les échanges et les compteurs restent inchangés et la prochaine requête reprend l’échange précédent.
- Après ce changement, lancer `/clear`. Les anciens échanges restent visibles. `/context` est vide, les compteurs sont réinitialisés et la requête suivante ne contient que la nouvelle question.
- Resélectionner le fournisseur actif depuis `/provider`. Le catalogue est rechargé et le modèle actif est surligné. Valider ce modèle ne change ni le contexte ni les compteurs.
- Annuler un choix avec `Échap`, puis essayer un fournisseur indisponible. Vérifier que l’erreur est lisible et que la session initiale reste utilisable. Au démarrage sans argument, vérifier qu’`Échap` permet de revenir au premier menu puis de quitter.
- Ouvrir `/provider` avec un serveur local qui annonce un modèle et un serveur indisponible. Seul le premier reçoit une coche. Sur les lignes locales, vérifier que `F1` ouvre la documentation correspondante.
- Avec un profil ChatGPT dédié à la recette, vérifier que le menu n’ouvre pas le navigateur à lui seul. Demander la connexion et vérifier la coche après succès. Sur la ligne OpenAI, annuler une première déconnexion, puis en confirmer une : la coche disparaît, le contexte reste disponible et une question n’est pas envoyée à OpenAI avant reconnexion.
