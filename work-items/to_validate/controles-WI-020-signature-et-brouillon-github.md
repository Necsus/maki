# Recette du WI-020

Utiliser le brouillon de recette `v0.0.1` sans le publier ni exécuter les installateurs. Les étapes déjà effectuées peuvent être vérifiées dans l’historique GitHub, sans envoyer de nouveau tag.

- [ ] Reprendre la procédure de [RELEASE.md](../../RELEASE.md) sur le [run de recette](https://github.com/Necsus/maki/actions/runs/50084001078) : le tag déclenche les contrôles, puis la signature attend mon approbation avant la création du brouillon.
- [ ] Ouvrir le brouillon `Maki v0.0.1` : le tag `v0.0.1`, les notes, les six archives, `checksums.txt`, `checksums.txt.sig`, `install.sh` et `install.ps1` sont présents.
- [ ] [Vérifier la signature](../../RELEASE.md#vérifier-une-archive) avec le certificat local de recette, puis répéter sur une copie modifiée de `checksums.txt` sans changer la signature : seule la version intacte affiche `Verified OK`.
- [ ] Laisser le brouillon non publié et lancer `maki update --check` : le client ne propose pas `v0.0.1`. En l’absence de toute version stable publiée, GitHub répond `HTTP 404`. La publication reste ma décision explicite.
