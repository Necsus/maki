# Contrôles fonctionnels — WI-086

- [ ] Dans l’environnement validé, demander une commande purement locale puis un transfert vers un témoin TCP d’essai (`127.0.0.1`) : la première réussit, le second est bloqué sans proposition d’autorisation et le témoin ne reçoit rien.
- [ ] Depuis un sous-processus dans le dossier de lancement, tenter de joindre un relais local factice (y compris via une socket Unix placée dans le projet) : le relais ne reçoit aucune demande et la commande n’est pas rejouée.
- [ ] Sans protection disponible (plateforme non validée ou confinement indisponible), vérifier que `/context` ne propose pas `bash` et que la conversation avec le fournisseur reste possible.
