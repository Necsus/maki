# WI-006 : Observer le contexte conversationnel et le cache d’OpenAI

## Objectif

Vérifier ce que Maki renvoie à OpenAI à chaque question et quelle part de l’entrée OpenAI déclare avoir réutilisée. Pouvoir poursuivre une conversation, inspecter les échanges qui partiront au prochain envoi et repartir de zéro sans quitter Maki.

## Périmètre

- Limiter l’expérience aux sessions OpenAI avec entrée interactive, en TUI et en mode texte, y compris avec `-debug`. Préserver le comportement actuel d’oMLX, d’Ollama et des scripts avec entrée redirigée : les questions restent indépendantes.
- Conserver en RAM dans `internal/agent` tous les tours réussis depuis le lancement ou le dernier `/clear`. Un tour associe la question `user` et la réponse `assistant` complète. Renvoyer ces paires dans l’ordre chronologique, puis la question courante une seule fois : `[Q1]`, puis `[Q1, R1, Q2]`, puis `[Q1, R1, Q2, R2, Q3]`.
- `/context` affiche les rôles et les textes qui précéderont la prochaine question, ou indique que l’historique est vide. Afficher aussi les statistiques de la dernière inférence réussie du contexte courant. `/clear` réinitialise cet historique et ces indicateurs, sans demander à OpenAI de vider son cache. Ces deux commandes sont locales : aucun appel au fournisseur, aucune entrée dans l’historique.
- Dans la TUI, afficher les indicateurs en bas à droite, sur la ligne du dossier. Exemple : `↑ 12.4k  ↓ 842  ◈ 10.2k  82.6%`. Dans `/context`, donner les valeurs entières avec leurs libellés. Adapter le rendu aux petites fenêtres et à `NO_COLOR`.
- À l’implémentation, actualiser le [README](../../README.md#conversation) et l’[expérience du cadrage](../../CADRAGE.md#comment-mener-une-expérience). Signaler que le volume retransmis augmente à chaque tour et que les traces `-debug` peuvent contenir toute la conversation. `/clear` n’efface ni les traces déjà écrites ni les requêtes déjà envoyées.

## Contraintes

- Préserver les rôles, espaces et retours à la ligne. Ne jamais inclure les décorations, commandes locales, statistiques ou diagnostics dans `input`. Neutraliser les séquences de contrôle pour l’affichage sans modifier les messages transmis.
- Publier les fragments via `io.Writer` dès réception, sauf en debug partagé. Ajouter la paire et remplacer les statistiques uniquement après succès de `Provider.Chat` et confirmation `response.completed`, sans annulation ni erreur d’écriture. Après une interruption ou un échec, le texte partiel peut rester visible mais le contexte précédent reste intact.
- Lire les mesures fournies dans `response.usage` de l’événement final : `↑` pour `input_tokens`, `↓` pour `output_tokens`, `◈` pour `input_tokens_details.cached_tokens`. Les tokens réutilisés font partie de l’entrée. Calculer le taux sur les valeurs entières : `100 × cached_tokens / input_tokens`. Ce taux ne mesure pas le remplissage de la fenêtre.
- Afficher `—` pour une mesure absente ou un taux non calculable, notamment si l’entrée vaut zéro. Distinguer une valeur nulle explicitement rapportée d’une valeur absente. Une réponse valide sans statistiques reste un tour réussi et ne reprend pas les chiffres du tour précédent.
- Conserver `store: false` et les options actuelles. Ne pas utiliser `previous_response_id`, de conversation distante ou de réglage du cache. Un préfixe identique [peut être réutilisé par OpenAI](https://developers.openai.com/api/docs/guides/prompt-caching), sans garantie. Une nouvelle instance de Maki démarre toujours avec un historique vide, même avec le même profil.
- Aucun plafond en tours, aucune sélection, compaction ou suppression automatique. Si la fenêtre est dépassée, signaler le refus sans nouvelle tentative ni modification de l’historique. L’utilisateur décide de lancer `/clear`.
- Pas de persistance locale par Maki, de modification de l’authentification ni de nouvelle dépendance. Garder les détails du protocole OpenAI hors de l’agent. Reporter la jauge de remplissage tant que la capacité effective du modèle n’est pas connue.

## Validation technique : agent

- Suivre les [vérifications du README](../../README.md#tests) et contrôler `gopls`. Utiliser des fournisseurs et transports simulés, sans serveur ni compte réel.
- Comparer `/context` au JSON `input` capturé, y compris après plus de huit tours et avec des textes multilignes. Vérifier l’ordre, l’absence de doublons et de présentation, `store: false`, l’absence d’appel pour les commandes, la remise à zéro et l’isolation de deux instances.
- Suspendre le flux entre deux fragments et vérifier que le premier est déjà affiché. Simuler une annulation avant et après le premier fragment, une fin sans confirmation, une erreur d’écriture, une erreur fournisseur et un refus pour contexte trop long. Si Q2 échoue, l’envoi suivant doit être `[Q1, R1, Q3]` et les dernières mesures réussies doivent rester inchangées jusqu’au succès suivant.
- Simuler `12 400` tokens d’entrée, `842` de sortie et `10 240` réutilisés : le taux arrondi à une décimale vaut `82,6 %`. Vérifier aussi un cache à zéro, une entrée à zéro et des statistiques partielles ou absentes après un tour renseigné.
- Vérifier les commandes en TUI et en texte interactif, le redimensionnement, `NO_COLOR`, les traces partagées ou redirigées et l’absence de régression pour l’entrée redirigée, oMLX et Ollama.

## Acceptation fonctionnelle : auteur de Maki

- Avec OpenAI, `-debug` et des données non sensibles, demander une présentation de Riftbound. Lancer `/context`, puis demander « Comment jouer ma première partie ? ». Le deuxième `POST /v1/responses` contient exactement la paire affichée puis la relance. L’inspection n’a déclenché aucun `POST`.
- Dans la TUI avec les traces redirigées séparément, terminer un échange puis interrompre une longue réponse avec `Échap`. Vérifier dans `/context` et dans le prochain `input` que seul l’échange réussi précède la nouvelle question. Les indicateurs ne changent pas à l’interruption.
- Envoyer un texte long non sensible. Comparer les indicateurs de la TUI aux valeurs de `/context`. Lancer `/clear`, vérifier que l’historique et les indicateurs sont réinitialisés, puis renvoyer le même texte. Le nouvel `input` ne contient que ce texte. Comparer les tokens réutilisés sans exiger de gain : zéro et une mesure indisponible sont deux observations distinctes.
- Quitter puis relancer Maki avec le même profil. `/context` indique une session vide et la première requête ne contient que la nouvelle question, indépendamment de l’état du cache d’OpenAI.
