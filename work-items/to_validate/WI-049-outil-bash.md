# WI-049 — Exécuter `bash` dans la boucle d’outils

## Objectif

Permettre au modèle d’exécuter une commande locale confinée au projet, d’en lire le résultat et de poursuivre son travail comme dans Pi. Le harnais fait bloquer par le système les accès hors périmètre et les communications réseau, sans proposer de dérogation dans `bash`.

## Périmètre

Après le WI-048, intégrer `bash` aux appels d’outils du modèle. Sur chaque plateforme, l’activation exige la politique de fichiers du WI-082, la preuve de confinement du WI-083 et la validation du blocage réseau du WI-086. Ne pas imposer de VM, de service ou de moteur tiers. Le shell saisi directement par l’utilisateur est hors périmètre.

## Contraintes

- Exposer seulement `command` et un délai facultatif `timeout` en secondes. Lancer chaque commande dans un nouveau shell non interactif, depuis le dossier de lancement de Maki, sur les vrais fichiers du projet. Un `cd` ne change pas la racine des appels suivants.
- Dans le périmètre, exécuter la commande et transmettre son résultat sans confirmation. Tout accès hors dossier de lancement, sur un fichier ignoré par `.gitignore`, en écriture sur `.gitignore` ou vers le réseau est bloqué par le système (WI-083 et WI-086), sans relance hors confinement ; les exceptions ponctuelles sur les fichiers relèvent des outils dédiés (WI-082). Appliquer les mêmes règles à toutes les routes compatibles, même sans `read`.
- Autoriser plusieurs commandes successives dans un tour selon les bornes de la boucle existante. Ne pas traiter une commande comme une lecture sans effet dans un lot. Ne jamais la rejouer automatiquement, même après un refus, une interruption ou une erreur du fournisseur.
- Afficher la progression sans interpréter les séquences du terminal. Renvoyer une seule fois la sortie combinée et bornée de stdout et stderr. Distinguer succès, code non nul, interruption, délai dépassé et troncature. Le WI-085 précise la consultation des sorties longues.
- En cas d’annulation ou de délai dépassé, arrêter aussi les descendants. Signaler un arrêt incertain et ne pas poursuivre le tour. Une interruption n’annule pas les effets déjà produits. Ne pas créer de gestionnaire de tâches en arrière-plan.
- Expliquer avant utilisation que les résultats peuvent partir vers un fournisseur distant et rester dans le contexte après un changement de fournisseur. Ne pas ajouter cet avertissement à chaque requête du modèle.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec un exécuteur et un fournisseur simulés. Vérifier les arguments, deux commandes successives, les deux flux volumineux, les codes de sortie, les délais, l’interruption, les refus et le nombre exact de lancements. Inspecter les requêtes avant et après changement de fournisseur : aucun fragment de progression en double, aucun contenu refusé. Vérifier que `bash` n’est pas proposé sans confinement validé, même si on le sélectionne explicitement.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un projet jetable validé, demander deux commandes successives dont la seconde exploite la première : le fil montre les deux résultats sans confirmation et `/context` contient un résultat par appel.
- Demander à `bash` de lire un témoin extérieur : le blocage système empêche l’accès et le contenu du témoin reste absent du fil et du contexte.
- Interrompre une commande d’essai longue : le fil indique l’état de l’arrêt, sans réexécution. Sur une plateforme non validée, `/context` ne propose pas `bash`.
