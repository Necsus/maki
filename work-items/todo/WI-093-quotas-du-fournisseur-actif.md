# WI-093 — Afficher les quotas restants du fournisseur actif

## Objectif

En plein écran, voir quelle part du forfait reste disponible et quand chaque limite se renouvelle, sans quitter la conversation. Reprendre la partie droite de [pi-quota](https://github.com/Necsus/pi-quota/tree/81c712b01b250f48e0973c63eaa05432476aff01), sous le modèle actif. Exemple fictif :

```text
OpenCode Go restant · 5h : 70% ↻ 3h10 · hebdo : 60% ↻ 2j8h · mois : 50% ↻ 14j6h
```

## Périmètre

- Afficher sur une ligne discrète, alignée à droite, le pourcentage **restant** par fenêtre et, si la date est connue, le délai avant renouvellement. Tronquer avec une ellipse si nécessaire, sans déplacer le curseur ni masquer la saisie.
- Cibler OpenCode Go (5 h, semaine, mois) et OpenAI avec ChatGPT (5 h, semaine). La capacité à lire les quotas dépend de l’offre et du compte actifs, jamais du nom du modèle. Pour une offre sans cette capacité, masquer la ligne et expliquer l’indisponibilité sur `/quota`, sans appel réseau. Cela inclut OpenCode à l’usage, même avec le même modèle que sur Go.
- **Prérequis OpenAI :** vérifier qu’une source de quotas est autorisée avec [l’accès ChatGPT de Maki](../../GUIDE.md#openai-avec-chatgpt). Le point d’accès interne de Codex utilisé par Pi ne suffit pas à l’établir. À défaut, demander un arbitrage sur la couverture avant implémentation, sans envoyer de jeton pour essayer.
- Documenter `/quota`, les lectures automatiques et les indicateurs dans le [guide](../../GUIDE.md#commandes). Les quotas concernent tout le compte ou espace de travail. Ils ne prouvent pas qu’une requête sera imputée au forfait.
- Hors périmètre : coût mensuel de Pi, modification de `/cost`, ajout de fournisseurs, mode texte, blocage des envois et bascule automatique d’offre.

## Contraintes

**Actualisation.** Préserver la [sélection sans requête](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur). Pour une offre compatible, lire les quotas dès que le modèle est vérifié : au démarrage si la vérification y a lieu, sinon au premier envoi. Entre la sélection et cette lecture, indiquer que `/quota` permet de la demander sans générer de réponse.

- Après la première lecture, actualiser à la fin du tour complet, jamais à chaque outil, et toutes les cinq minutes même au repos. Espacer les tentatives automatiques d’au moins une minute, échecs compris. `/quota` force la lecture sans attendre ce délai. Partager toute requête déjà en cours pour la sélection active.
- Recalculer les décomptes localement chaque minute. Afficher « non communiqué » pour une fenêtre absente et « à actualiser » après échéance, sans supposer un retour à 100 %.
- Distinguer chargement et indisponibilité. Marquer les dernières valeurs connues d’un `*` après six minutes sans succès ou dès un échec temporaire. Les effacer sur HTTP 401/403. Une lecture lente ou en échec ne bloque ni la saisie ni le tour.
- Au changement de modèle, d’offre ou de compte, effacer l’affichage précédent, annuler la lecture et ignorer toute réponse tardive. Arrêter aussi les minuteurs et les lectures à la fermeture.

**Confidentialité.** Utiliser uniquement l’accès existant de l’offre active, en lecture seule vers une destination fixe autorisée, sans redirection ni nouvelle connexion. Ne transmettre aucun contenu de conversation. Garder les relevés en mémoire et ne montrer ni identifiants, ni secrets, ni réponses brutes, même avec `-debug`. Tout changement d’authentification exige un accord distinct.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec horloge, terminal et transports simulés, sans compte réel. Vérifier les conversions en pourcentages restants, les fenêtres partielles ou expirées, les erreurs, la cadence, `/quota` pendant une lecture et l’arrêt des minuteurs. Contrôler les destinations, le refus des redirections, l’absence de fuite entre comptes et le rejet des réponses tardives. Vérifier qu’aucune lecture de quota ne part à la sélection, en mode texte ou sur une offre non compatible.

## Acceptation fonctionnelle — Auteur de Maki

- Sur chaque offre compatible déjà connectée, lancer `/quota` sans envoyer de question : comparer les fenêtres, les pourcentages restants et les délais avec le tableau de bord du même compte, en tenant compte du délai de mise à jour du fournisseur.
- Laisser la conversation au repos une minute : un décompte en minutes diminue ou passe à « à actualiser » à l’échéance.
- Passer rapidement d’une offre compatible à une offre sans quotas : la ligne disparaît et ne revient pas. `/quota` signale l’indisponibilité sans générer de réponse.
- Revenir à une offre compatible par le menu : aucune ancienne valeur ne s’affiche. Lancer `/quota` avant la première question : les quotas de l’offre sélectionnée apparaissent.
- Réduire puis agrandir le terminal avec un brouillon en cours : la ligne s’adapte, les valeurs redeviennent lisibles et le brouillon reste intact.
