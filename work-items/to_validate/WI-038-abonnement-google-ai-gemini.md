# WI-038 — Choisir entre Maki et Antigravity avec /harness

## Objectif

Utiliser Antigravity avec Google AI Pro depuis le TUI de Maki. Choisir le harnais une fois, puis converser dans l’éditeur habituel. `/harness` choisit l’agent qui conduit la conversation. `/provider` choisit le fournisseur d’inférence du harnais Maki.

## Périmètre

- En plein écran, ouvrir `/harness` entre deux tours. Proposer « Maki » et « Antigravity », avec le harnais actif surligné. Démarrer sur Maki. Parcourir le menu ou l’annuler ne lance aucun processus et ne change rien à la conversation.
- À la sélection d’Antigravity, présenter le dossier de travail, les accès du CLI et les conditions de consommation avant confirmation. Lancer ensuite le [CLI officiel `agy acp`](https://antigravity.google/docs/cli/acp/) déjà installé et connecté par l’utilisateur. Maki dialogue avec lui en JSON-RPC sur les entrées et sorties standard.
- Afficher le harnais actif près de l’éditeur. Envoyer les messages ordinaires à la même session Antigravity jusqu’au changement de harnais. Afficher les réponses au fil de l’eau, les actions et les demandes de permission. `Échap` interrompt le tour en cours.
- Au retour sur Maki, fermer le processus Antigravity et retrouver la conversation, le fournisseur et le modèle de Maki. Une nouvelle activation d’Antigravity ouvre une session vierge. Annoncer cette conséquence avant de quitter Antigravity.
- Documenter `/harness`, les prérequis, les commandes disponibles et les limites du forfait dans le [guide](../../GUIDE.md#commandes). Hors périmètre : mode texte, persistance du choix, reprise de sessions externes, autres harnais et accès direct à Gemini.

## Contraintes

- Respecter la [section 6 des conditions Google](https://antigravity.google/terms/). Antigravity conserve sa boucle, ses outils, ses appels au modèle et sa connexion Google. Ne pas utiliser `agy` comme relais d’inférence pour Maki ni lire, copier ou renouveler ses jetons.
- Isoler les conversations dans les deux sens, y compris le rappel de saisie. Ne transmettre ni historique, ni instructions, ni résultats d’outils de l’autre harnais. Le dossier de travail reste partagé : changer de harnais n’annule aucune modification de fichier.
- Sous Antigravity, ne pas afficher les compteurs de Maki comme ceux du CLI. Les commandes propres à Maki, dont `/provider`, `/model`, `/context` et `/tools`, indiquent comment revenir sur Maki sans modifier sa session ni transmettre la commande au CLI. `/harness` et `/quit` restent locales.
- Ne jamais approuver automatiquement une demande de permission ACP. Les règles de Maki ne restreignent pas à elles seules le processus externe. Si le CLI ne permet pas de respecter les accès convenus, suspendre pour arbitrage.
- Vérifier avant le premier envoi que le CLI utilise le forfait Pro sans bascule vers une clé API, un projet facturé ou des crédits supplémentaires. Si cette garantie manque, bloquer l’envoi et expliquer pourquoi.
- En cas de CLI absent, de connexion requise, de quota atteint ou de rupture du protocole, signaler le problème sans diagnostic brut, reconnexion ni renvoi automatique. Ne jamais rediriger un message vers l’autre harnais. À la fermeture, arrêter le processus et ignorer ses événements tardifs.

## Validation technique — Agent

- Avant l’implémentation, vérifier les capacités de la version ciblée de `agy acp` concernant les permissions et la consommation du forfait. Soumettre toute garantie manquante à l’auteur avant de poursuivre.
- Suivre les [tests du README](../../README.md#tests) avec un faux processus [ACP](https://agentclientprotocol.com/protocol/overview), sans compte ni appel réel. Vérifier la sélection, l’initialisation, deux tours dans une même session, le flux, le refus de permission, l’annulation et l’arrêt du processus.
- Simuler un accès ou une facturation indéterminés, une erreur de démarrage, une rupture en cours de réponse et un événement tardif après changement de harnais. Vérifier l’isolation des historiques, l’absence d’envoi au mauvais destinataire et la restauration de la session Maki.

## Acceptation fonctionnelle — Auteur de Maki

Pour les essais réels, utiliser un dossier de démonstration sans données sensibles. Vérifier dans Antigravity le compte Pro actif et l’absence de dépassement payant autorisé.

- Depuis une conversation Maki, ouvrir `/harness`, surligner Antigravity puis annuler : la conversation et le harnais actif restent inchangés.
- Confirmer Antigravity : son nom apparaît près de l’éditeur. Envoyer « Retiens le mot coquelicot », puis « Quel mot ? » sans préfixe : les deux tours apparaissent dans la même conversation Antigravity.
- Saisir `/provider` sous Antigravity : Maki explique comment changer de harnais sans ouvrir le catalogue ni envoyer la commande à Antigravity.
- Refuser une action soumise à confirmation par Antigravity : le refus est visible et l’action n’est pas exécutée. Interrompre ensuite un tour avec `Échap` : le TUI rend la saisie disponible sans annoncer un succès.
- Revenir sur Maki avec `/harness` : le fournisseur, le modèle et la conversation d’origine réapparaissent. Ni `/context` ni le rappel de saisie ne contiennent les messages envoyés à Antigravity.
- Comparer le relevé Antigravity avant et après l’essai. Si le relevé ne distingue pas le forfait Pro d’un débit supplémentaire, laisser ce critère en attente.
