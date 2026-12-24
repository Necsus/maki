# WI-087 — Contrôler la transmission des secrets aux modèles

## Objectif

Bloquer avant envoi une requête qui contient un secret détecté. Permettre à l’utilisateur de masquer la valeur ou d’autoriser sa transmission, par exemple pour une clé de test. Appliquer exactement la même règle à tous les fournisseurs, locaux ou distants.

## Périmètre

Contrôler dans le harnais le contenu destiné au modèle avant chaque inférence : instructions, saisie, historique, résumés, arguments et résultats d’outils. Inclure les relances, le compactage manuel ou automatique et les envois après changement de destinataire. Les identifiants utilisés par le transport pour authentifier la requête ne font pas partie du contenu destiné au modèle.

Ce contrôle est indépendant des permissions de fichiers et du blocage réseau du WI-086. Il n’accorde aucun droit sur le service qui a émis une clé et ne garantit pas la détection de tous les secrets.

## Contraintes

- Détecter localement, en Go, sans nouvelle dépendance, appel réseau ni recours à un modèle. Couvrir les formats reconnaissables de clés API, jetons, clés privées, chaînes de connexion avec identifiants et mots de passe associés à un libellé explicite. Documenter les limites et faux positifs. Ne jamais supposer qu’une valeur est inoffensive d’après son nom ou son emplacement dans les tests.
- Contrôler la requête avant toute trace de son contenu et avant de transmettre le moindre fragment au fournisseur. Ne prévoir aucune exemption par fournisseur, modèle, protocole ou lieu d’exécution. Si le contrôle échoue, bloquer l’envoi.
- Pour chaque secret distinct, montrer localement le type, la source disponible, une valeur masquée et le destinataire. Proposer de refuser l’envoi, de masquer cette valeur, de l’autoriser une fois ou de l’autoriser pour la session. Par défaut, sur annulation ou sans interface de décision, ne rien envoyer si une décision manque. Un accord pour une valeur ne couvre pas les autres.
- Masquer toutes les occurrences de la valeur choisie dans le contenu envoyé et conserver la version masquée de ce nouvel échange dans le contexte. Préserver la structure des appels et résultats. Si le masquage est impossible sans invalider la requête, la bloquer. Ne jamais rejouer un outil pour produire un résultat différent.
- Un accord ponctuel couvre une seule requête vers le destinataire affiché. Prévenir qu’un secret transmis en clair peut rester dans l’historique : le contrôler à nouveau à chaque envoi, y compris au tour suivant. Si le contenu ou le destinataire change avant envoi, réévaluer la décision.
- Limiter l’accord de session à la valeur exacte, au dossier de lancement et à la connexion active (fournisseur, point d’accès, modèle et compte). L’invalider au changement de destinataire, à la reconnexion ou en fin de session. Permettre sa révocation via `/permissions`. Une révocation ne retire pas les données déjà reçues par le fournisseur.
- Ne pas conserver de secret en clair dans les permissions, les diagnostics ou les traces `-debug`, même après autorisation. Ne pas ajouter les règles de détection ou les décisions locales au contexte du modèle.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des fournisseurs simulés locaux et distants et des valeurs synthétiques non fonctionnelles. Vérifier les contenus réellement remis au transport, le nombre d’envois et les traces. Couvrir saisie directe, résultats d’outils, historique, compactage, plusieurs secrets dont un répété, faux positifs, erreur de détection et mode non interactif. Vérifier le masquage, le refus sans rejeu, l’expiration de l’accord ponctuel et la révocation. Refaire le même scénario après changement de modèle, de compte ou de fournisseur, puis retour au destinataire initial.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un témoin synthétique détectable, refuser une transmission sur une route locale puis sur une route distante simulées : la même décision est demandée et aucun des deux fournisseurs ne reçoit la requête.
- Masquer un témoin répété dans une sortie d’outil : le fournisseur et `/context` montrent les substitutions, sans nouvel appel de l’outil. La trace de diagnostic n’expose pas la valeur.
- Autoriser une clé de test fictive une fois : la requête contient cette valeur, puis sa présence dans l’historique déclenche une nouvelle demande à l’envoi suivant.
- Autoriser la session pour un témoin : une autre valeur demande un accord distinct. Révoquer via `/permissions`, puis vérifier qu’un nouvel accord est nécessaire. Renouveler l’accord et changer de fournisseur : il ne suit pas le contexte.
