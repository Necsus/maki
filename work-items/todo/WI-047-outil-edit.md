# WI-047 — Modifier un passage précis avec `edit`

## Objectif

Permettre au modèle de proposer un remplacement localisé et à l’utilisateur de vérifier exactement ce qui changera avant d’autoriser l’écriture.

## Périmètre

Après le WI-046, ajouter `edit` au catalogue commun pour un fichier texte ordinaire existant, un texte source non vide et un remplacement littéral. Le harnais applique les mêmes contrôles sur toute route compatible. Exiger une occurrence unique. Exclure création, suppression de fichier, modifications multiples et permission de session. Faire approuver la politique d’écriture, les limites, la préservation des métadonnées et les garanties de concurrence par plateforme avant réalisation. Ne pas activer l’outil si ces garanties manquent.

## Contraintes

- Confiner la cible au dossier de lancement et à ses sous-dossiers. Refuser les chemins exclus, liens et cibles ambiguës. La lecture préparatoire fait partie de `edit` : obtenir son autorisation avant de préparer la comparaison, même si `read` est actif. Ne transmettre aucun contenu local supplémentaire pour produire l’aperçu.
- Présenter localement le chemin, les différences exactes, le destinataire et le résultat prévu. Exiger un accord ponctuel distinct pour appliquer cette version et transmettre le statut. Ni une lecture automatique ni un accord de parcours ne permettent d’écrire.
- Si la cible ou son contenu a changé depuis l’aperçu, arrêter sans écraser la modification concurrente. Préserver les octets hors remplacement. Ne pas laisser de fichier partiellement réécrit. Distinguer absence de changement, échec et modification effective.
- Limiter le tour à une mutation, suivie au plus d’une inférence de réponse finale sans autre exécution. Ne renvoyer qu’un statut borné. Le fil distingue la mutation de la relance. Un changement de fournisseur conserve le contexte sans rejouer la modification ni transférer l’accord. Si la relance échoue, signaler que la modification reste sur disque, sans réessai ni annulation implicite.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) uniquement sur des fichiers temporaires synthétiques avec un fournisseur simulé. Comparer les octets avant et après. Couvrir zéro, une et deux occurrences, fins de ligne, refus aux deux étapes, substitution de cible, modification concurrente, panne d’écriture et échec après mutation. Vérifier le nombre d’écritures et le contenu du retour au modèle.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une copie jetable, refuser le remplacement présenté : le fichier reste identique. Autoriser ensuite un remplacement unique : seule la différence annoncée apparaît sur disque.
- Demander un remplacement dont le texte apparaît deux fois : Maki signale l’ambiguïté sans modifier le fichier.
- Modifier la copie dans un éditeur pendant la confirmation puis accepter l’ancien aperçu : Maki signale le conflit et conserve la version de l’éditeur.
