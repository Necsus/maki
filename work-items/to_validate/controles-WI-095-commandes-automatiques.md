# Recette du [WI-095](WI-095-commandes-automatiques.md)

Dans un dossier d’essai, demander au modèle les appels exacts ci-dessous. Vérifier la commande réellement demandée dans le fil.

- [ ] Demander au shell exactement `pwd` : le fil indique `automatic (no shell started)` sans demander d’accord. Vérifier dans `/context` qu’un seul résultat contient le chemin du dossier de lancement.
- [ ] Sous Windows, répéter avec `Get-Location` : le même chemin est renvoyé sans confirmation, sans tableau PowerShell.
- [ ] Demander `pwd; echo suite` en un seul appel : la commande entière attend un accord. Refuser avec `Échap` : aucune partie de la commande ne s’exécute.
- [ ] Demander `git status` via le shell : la commande attend un accord. Refuser et consulter `/permissions` : seules les formes exactes `pwd` et, sous PowerShell, `Get-Location` sont automatiques.
