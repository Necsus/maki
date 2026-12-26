# WI-099 — Choisir le modèle Antigravity avec /model

## Objectif

Afficher le modèle actif d’Antigravity dans le TUI et permettre d’en changer en cours de session avec `/model`, sans quitter le harnais ni modifier le modèle configuré pour Maki.

## Périmètre

- Lors de `session/new`, lire `models.currentModelId` et `models.availableModels` (`modelId`, `name`) retournés par `agy acp`, puis exposer ces informations dans `acp.SessionInfo`.
- Afficher le modèle actif d’Antigravity près de l’éditeur (et sur l’écran d’accueil Antigravity) aux côtés du forfait `Google AI Pro`, avec troncature propre sur fenêtre étroite.
- Rendre `/model` disponible dans le menu des commandes locales sous Antigravity, entre deux tours. Ouvrir un sélecteur listant les variantes annoncées par `models.availableModels` avec le modèle actif surligné. Parcourir ou annuler avec `Échap` n’envoie aucune requête ACP et conserve le modèle courant.
- À la confirmation d’un autre modèle, appeler la méthode JSON-RPC `session/set_model` (`sessionId`, `modelId`) sur la session ACP active, puis mettre à jour le modèle affiché. La conversation Antigravity en cours se poursuit dans la même session.
- Mettre à jour la section `/harness` du [guide](../../GUIDE.md#choisir-un-harnais-avec-harness) pour documenter `/model` sous Antigravity.
- Hors périmètre : sélection séparée de `thought_level` via `configOptions`, changement de `mode` ACP, persistance du choix entre sessions ou lancements, arguments CLI, mode texte et autres harnais.

## Contraintes

- Conserver toutes les garanties du [WI-038](../done/WI-038-abonnement-google-ai-gemini.md) : forfait `g1-pro-tier`, mode de revue `default`, aucune auto-approbation ACP, aucun accès aux jetons ou réglages d’Antigravity.
- Isoler strictement les sélections : changer le modèle sous Antigravity ne modifie ni le fournisseur, ni le modèle, ni l’état sauvegardé (`~/.maki/state.json`) du harnais Maki. Au retour sur Maki, le fournisseur et le modèle Maki d’origine réapparaissent.
- Ne jamais exposer le sélecteur ACP `mode` ni modifier le mode de revue `default` lors d’un changement de modèle.
- Si `availableModels` est vide ou absent, `/model` affiche un message explicite sans envoyer `session/set_model`.
- Si `session/set_model` échoue ou si la connexion ACP est rompue, signaler l’erreur sans diagnostic brut, sans reconnexion ni renvoi automatique, conserver l’affichage cohérent avec l’état connu et ne jamais rediriger vers Maki. Ignorer toute réponse tardive après annulation ou changement de harnais.
- Interdire l’ouverture de `/model` pendant un tour Antigravity en cours ou une demande de permission ACP active.

## Validation technique — Agent

- Suivre les [tests du README](../../README.md#tests) avec un faux processus ACP, sans compte ni appel réel.
- Vérifier le décodage de `models.availableModels` et `models.currentModelId`, le filtrage d’entrées invalides, l’envoi de `session/set_model` avec les bons paramètres et la mise à jour de `SessionInfo`.
- Vérifier dans le TUI : l’affichage du modèle actif, la présence de `/model` sous Antigravity, l’annulation avec `Échap` sans appel ACP, le changement effectif de modèle, l’absence d’impact sur la session et le modèle Maki au retour, les cas `availableModels` vide, erreur JSON-RPC / rupture protocole et réponse tardive après changement de harnais.

## Acceptation fonctionnelle — Auteur de Maki

Pour les essais réels, utiliser un dossier de démonstration sans données sensibles, avec le compte Google AI Pro vérifié comme pour le WI-038.

- Activer Antigravity avec `/harness` : le nom du modèle actif apparaît près de l’éditeur aux côtés de `Google AI Pro`.
- Ouvrir `/model` sous Antigravity, déplacer le curseur sur un autre modèle puis annuler avec `Échap` : le modèle affiché reste inchangé.
- Rouvrir `/model`, choisir un autre modèle disponible puis confirmer : le nouveau modèle apparaît près de l’éditeur, et un échange envoyé ensuite se poursuit dans la même session Antigravity.
- Revenir sur Maki avec `/harness` : le fournisseur et le modèle Maki d’origine réapparaissent inchangés.
