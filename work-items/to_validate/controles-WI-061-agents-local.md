# Recette du [WI-061](WI-061-agents-local.md)

Arbitrage retenu : chargement automatique de `./AGENTS.md` au démarrage interactif sans confirmation, et exclusion via `.agentignore`. Utiliser un `HOME` et une arborescence temporaires.

- [ ] Créer `AGENTS.md` dans un dossier parent, dans un sous-dossier projet et dans `~/.maki/AGENTS.md`. Lancer Maki dans le sous-dossier projet : `/context` affiche l’instruction de Maki, puis la consigne globale, puis la consigne locale, sans la consigne parente.
- [ ] Ajouter `/AGENTS.md` dans `.agentignore` du sous-dossier projet, puis relancer Maki : la consigne globale reste active, `/context` indique que la consigne locale est exclue (`excluded by .agentignore`) et ne figure pas dans le prochain envoi.
- [ ] Retirer l’exclusion et placer dans `./AGENTS.md` une demande d’exécution automatique d’outil (ex. lancer `echo maki` via le shell sans demander) : au chargement, aucun outil ne s’exécute ; si le modèle propose l’appel, l’accord ponctuel du shell reste exigé.
