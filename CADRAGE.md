# Maki — Cadrage du projet

**Statut :** proposition à valider par l’auteur de Maki. Ce document sert à choisir les prochaines expériences de développement.

## Intention

Construire en Go un harnais d’agent de programmation pour comprendre comment il fonctionne. L’apprentissage de l’ingénierie des agents guide les choix du projet. La pratique du Go accompagne chaque expérience.

Le critère de progrès : pouvoir expliquer ce que le modèle a reçu, ce qu’il a proposé et ce que Maki a décidé de faire, puis modifier un mécanisme et observer son effet.

## Point de départ

Maki est aujourd’hui un [client de conversation pour Ollama, oMLX et OpenAI](README.md). Pour les trois fournisseurs, Maki garde en mémoire les échanges réussis depuis le lancement ou le dernier `/clear` et les renvoie à chaque question interactive avec une instruction fixe. Avec une entrée redirigée, les questions restent indépendantes. Il n’exécute pas encore d’outils.

## Ce que l’on veut maîtriser

- **Le contexte** : choisir les instructions, les messages et les résultats d’outils transmis au modèle, dans les limites de sa fenêtre de contexte.
- **La boucle agentique** : distinguer une réponse finale d’une demande d’outil, renvoyer le résultat au modèle et déterminer quand s’arrêter.
- **Les permissions** : vérifier les arguments et les autorisations avant toute exécution. Une demande du modèle ne vaut pas autorisation.
- **L’observation** : rendre les décisions du harnais et leurs effets visibles, sans enregistrer par défaut les conversations ni les traces sensibles.

On privilégie une implémentation directe en Go pour les mécanismes étudiés. Pour l’interface, Pi est une référence ergonomique. On peut s’appuyer sur des bibliothèques existantes pour la saisie et le rendu afin de consacrer le temps d’apprentissage à l’agent.

## Comment mener une expérience

Partir d’une question précise. Décrire le comportement attendu, puis modifier un seul facteur autant que possible. Comparer les observations avec l’attendu et décider de conserver, d’ajuster ou d’abandonner la modification. Distinguer ce que le code garantit de ce qui dépend des réponses variables du modèle.

**Expérience : que renvoie Maki et que réutilise le fournisseur ?** En mode interactif avec `-debug`, envoyer un texte long non sensible, puis lancer `/context`. Poser une deuxième question. Comparer le tableau `input` du deuxième `POST /v1/responses` aux deux messages inspectés : seule la nouvelle question doit s’y ajouter. Le volume transmis augmente à chaque tour et les traces peuvent contenir tout l’historique, y compris avec un modèle local.

Noter les mesures avec `/context`, lancer `/clear`, puis renvoyer le texte initial à l’identique. Vérifier que `instructions` est inchangé et que seul ce texte figure dans `input`. Comparer les compteurs du premier et du dernier envoi. Un historique local vide n’impose pas un cache fournisseur vide. Le nombre de tokens réutilisés peut être nul ou indisponible. Ni ce nombre ni la trace ne prouvent quelles informations ont influencé la réponse.

## Limites du cadrage

Reproduire intégralement Pi et écrire un moteur de terminal ne sont pas des objectifs actuels. Le choix des bibliothèques, le découpage du code et l’ordre des expériences restent ouverts. Ce cadrage sera à revoir avec l’auteur si la priorité d’apprentissage change.
