# WI-088 — Transmettre des images aux modèles compatibles

## Objectif

Permettre à Maki de transmettre du texte et des images dans une même requête et de montrer à l’utilisateur quelles images le modèle recevra.

## Périmètre

Définir le comportement commun aux images jointes par l’utilisateur (WI-089) et aux résultats de `read` (WI-090). Couvrir les capacités de la route, la préparation des images, le transport et le contexte de conversation. Exclure la génération d’images, la reconnaissance de texte et l’affichage graphique dans le terminal.

## Contraintes

- Vérifier les capacités d’entrée du modèle et du protocole pour chaque origine de l’image, sans liste de fournisseurs autorisés. La prise en charge d’une image dans un message utilisateur ne prouve pas celle d’une image en résultat d’outil. Distinguer capacité confirmée, absente et inconnue.
- Si la compatibilité n’est pas établie, bloquer la requête concernée avant transmission et expliquer pourquoi. Ne pas supprimer silencieusement une image, changer de modèle ou envoyer les octets comme du texte. Préserver les conversations purement textuelles.
- Vérifier le format réel et borner le nombre d’images, les octets, les pixels décodés et la taille totale de la requête. Adapter la résolution aux limites de la route sans agrandir l’image. Avant réalisation, faire approuver les formats, les plafonds locaux et toute dépendance supplémentaire.
- Préserver l’ordre du texte et des images. Conserver en mémoire la version transmise pour les tours suivants, sans relire le fichier ni le presse-papiers. Revérifier la compatibilité à chaque envoi, y compris après changement de destinataire et lors du compactage. Un échec laisse la conversation intacte.
- Dans `/context`, distinguer les images du texte par leur origine, leur format, leurs dimensions et leur taille après préparation. Signaler un redimensionnement. Ne pas afficher les octets encodés dans le fil, les erreurs, `/context` ou `-debug`. Ne pas déduire un coût en tokens de la seule taille du fichier.
- Prévenir que les images en contexte peuvent suivre un changement de fournisseur. Le contrôle textuel du WI-087 reste applicable au texte associé, mais ne détecte pas les secrets visibles dans les pixels. Ne pas envoyer l’image à un service tiers pour la préparer.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des images synthétiques et des fournisseurs simulés. Inspecter les requêtes de chaque protocole pris en charge : ordre, type de contenu, dimensions et absence de doublons. Couvrir les limites avant décodage, les images invalides, les capacités inconnues, le changement de route, le compactage, `/clear` et les traces. Vérifier qu’aucune requête d’inférence incompatible ne part et que le transport du texte seul reste inchangé.

## Acceptation fonctionnelle — Auteur de Maki

- Avec une conversation d’essai contenant une image synthétique, ouvrir `/context` : l’image est identifiable à sa place dans l’échange, sans bloc de données encodées.
- Passer à un modèle uniquement textuel et poser une question : Maki explique le blocage avant envoi et conserve le contexte. Après `/clear`, une question textuelle peut partir.
- Sur une route compatible, compacter la conversation d’essai : après succès, `/context` montre le résumé qui remplace les échanges, sans conserver l’image dans le prochain envoi.
