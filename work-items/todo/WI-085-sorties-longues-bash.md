# WI-085 — Consulter une sortie longue du shell natif sans saturer le contexte

## Objectif

Donner au modèle la fin utile d’une sortie volumineuse et lui permettre de demander un autre passage sans relancer la commande.

## Périmètre

Après le WI-049, conserver la troncature commune à `bash` et `powershell` : les dernières 2 000 lignes ou 50 Kio de sortie combinée, selon la première limite atteinte. Distinguer ce que le terminal affiche, ce que Maki conserve localement et ce que le modèle reçoit.

## Contraintes

- Consommer les deux flux en continu avec une mémoire bornée. Ne pas couper un caractère en sortie ni interpréter de séquence de contrôle. Signaler les lignes partielles, les omissions et le statut de la commande.
- N’intégrer au contexte qu’un résultat borné par appel. Ne pas répéter les fragments de progression, ni transmettre automatiquement le reste lors d’un changement de fournisseur.
- Pour une sortie tronquée, permettre une lecture ciblée via `read` sans nouvel outil. Avant réalisation, faire approuver le lieu de stockage, le plafond sur disque et la durée de conservation. Ne pas élargir le périmètre du WI-082, exposer un chemin arbitraire ou imposer un stockage permanent.
- Si la conservation est impossible, incomplète ou expirée, l’indiquer sans annoncer une sortie intégrale disponible. Ne jamais rejouer la commande pour reconstituer des données manquantes.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) pour les deux shells avec des flux synthétiques aux seuils et au-delà, une ligne géante, de l’UTF-8 fragmenté, les deux flux simultanés, un stockage saturé et une interruption. Mesurer la taille des données envoyées et vérifier le nombre de lancements, la lecture ciblée, l’expiration et l’absence de données résiduelles après la durée approuvée.

## Acceptation fonctionnelle — Auteur de Maki

- Produire une sortie synthétique de plus de 2 000 lignes : `/context` montre la fin et la mention de troncature, sans doublons de progression.
- Demander un passage du début conservé : seul l’extrait demandé s’ajoute au contexte, sans second lancement de la commande.
- Demander un extrait expiré ou non conservé : Maki signale son indisponibilité sans relancer la commande.
