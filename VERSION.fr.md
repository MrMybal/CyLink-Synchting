# CyLink-Syncthing — Notes de version

[Retour au README](README.fr.md) · [English](VERSION.md)

**Variante CyLink : v2.1.7-cylink.2**<br>
**Moteur amont : Syncthing v2.1.7**<br>
**ABI C : 1 · Protocole du pont : 1**<br>
**Distribution : code source, branche `cylink`**

Cette publication en sources ne définit pas de niveau de maturité Alpha, Beta ou Stable et ne contient pas de paquets précompilés.

## Changements de cette variante CyLink

- Ajout du type de message applicatif BEP `0x4359` et de rappels de connexion, déconnexion et réception.
- Ajout de `lib/cylinkbridge` : pont local authentifié ou pont intégré utilisant des connexions en mémoire.
- Ajout de `cmd/libsyncthing` et de `cysyncthing.h` pour intégrer le moteur avec l’ABI C 1.
- Ajout de `lib/cylinkinproc` et du raccordement de l’API REST aux connexions HTTP en mémoire.
- Redirection des journaux du moteur intégré vers une sortie sélectionnable plutôt que vers la sortie standard de l’hôte.

L’exécutable séparé conserve la synchronisation ordinaire de Syncthing. L’intégration de la bibliothèque et son interface sont décrites dans le [guide d’intégration en anglais](README-CYLINK.md) et l’[en-tête C](cmd/libsyncthing/cysyncthing.h).

## Limites connues

- Une seule instance Syncthing par processus : les emplacements, rappels du protocole et d’autres états du moteur sont globaux au processus.
- Le trafic applicatif CyLink nécessite une version compatible sur les deux pairs. Les versions officielles peuvent synchroniser les fichiers et ignorent le type de message applicatif inconnu.
- Le pont sert un seul client hôte à la fois ; un nouveau client remplace le précédent.
- Le pont exécuté séparément accepte uniquement les adresses numériques de boucle locale et exige un jeton d’au moins 16 octets.
- La bibliothèque partagée nécessite cgo et un compilateur C adapté à la cible. Les commandes de compilation ne signifient pas qu’un binaire est fourni pour chaque plateforme.
- Le guide d’intégration `README-CYLINK.md` et les commentaires d’API du code sont actuellement en anglais.

## Problèmes et notes amont

Cette publication en sources ne possède pas de liste séparée de bugs confirmés. Consultez le [suivi des problèmes de CyLink-Syncthing](https://github.com/MrMybal/CyLink-Synchting/issues) pour les signalements.

Les notes de version de Syncthing sont conservées dans [relnotes/](relnotes/). Le [tag amont v2.1.7](https://github.com/syncthing/syncthing/tree/v2.1.7) identifie la base du moteur ; les paquets publiés en amont ne contiennent pas le canal applicatif CyLink.
