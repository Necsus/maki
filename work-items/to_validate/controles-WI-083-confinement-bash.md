# Contrôles fonctionnels — WI-083

- [ ] Sur macOS, provoquer une lecture puis une écriture extérieure depuis un sous-processus lancé par `bash` : les deux échouent sans exposer ni modifier le témoin, et sans relance hors confinement.
- [ ] Tenter de lire un fichier ignoré par `.gitignore` puis de modifier `.gitignore` depuis `bash` : les deux tentatives sont bloquées et les témoins restent intacts.
- [ ] Interrompre un essai avec un descendant (`Échap`) : constater son arrêt. Sans mécanisme disponible (ou sur plateforme non validée), constater le refus d’exécution et son motif local dans `/tools`.
