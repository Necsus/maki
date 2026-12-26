# WI-060 — Initialiser le contexte global depuis `AGENTS.md`

## Objectif

Définir une fois des consignes personnelles applicables aux conversations interactives de tous les projets et vérifier leur place dans le contexte avant l’envoi.

## Périmètre

Après le WI-012, indépendamment du stockage des sessions, proposer `maki/AGENTS.md` sous le [répertoire de configuration utilisateur](../../GUIDE.md#lancement), à côté de `state.json`. Faire valider le chemin par plateforme, la limite en octets, la politique de confiance et le consentement à la transmission avant réalisation. Ne pas créer de fichier par défaut. Exclure les scripts, les inclusions, l’expansion de variables et le rechargement à chaud.

## Contraintes

- Au démarrage interactif, lire uniquement le fichier global prévu. Accepter un fichier texte UTF-8 ordinaire, dans la limite approuvée. Un fichier absent ou vide laisse le préfixe du WI-012 inchangé. Signaler un lien, une erreur de lecture, un encodage invalide ou un dépassement sans injecter de contenu partiel.
- Distinguer dans `/context` l’instruction de Maki et les consignes globales. Montrer localement la source et son état, sans ajouter le chemin absolu aux instructions envoyées. Prévenir que les consignes actives sont transmises au fournisseur et peuvent figurer dans les traces `-debug`.
- Insérer le texte approuvé une seule fois après l’instruction de Maki, hors des échanges. Garder la version chargée stable entre les tours, après `/clear` et lors d’un compactage. Réévaluer l’accord de transmission si le destinataire change. Un texte ne confère aucune permission au harnais.
- Si le WI-057 est disponible, conserver, sous la politique de conservation approuvée, la référence à la version des consignes utilisée. À la reprise, détecter un changement ou une disparition avant le prochain envoi. Ne jamais activer automatiquement du texte issu d’un journal. Documenter le choix entre reprendre avec les règles actuelles et annuler.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) en isolant le répertoire de configuration et avec des fournisseurs simulés. Comparer les requêtes sans fichier, avec un fichier valide, vide, illisible, trop long, invalide ou remplacé. Vérifier l’ordre, la stabilité, l’absence de duplication après `/clear`, la reprise si disponible et l’absence de lecture en entrée redirigée. Ne pas utiliser les consignes personnelles réelles.

## Acceptation fonctionnelle — Auteur de Maki

- Dans une configuration d’essai, définir une consigne globale reconnaissable. Lancer Maki depuis deux projets : avant le premier envoi, `/context` indique la même consigne globale distincte de celle de Maki.
- Modifier le fichier d’essai pendant la conversation puis lancer `/clear` : la version chargée reste stable. Un nouveau lancement prend en compte la modification.
- Lancer sans fichier puis avec un fichier invalide : dans le premier cas le préfixe habituel reste intact, dans le second Maki explique pourquoi la consigne est inactive.
